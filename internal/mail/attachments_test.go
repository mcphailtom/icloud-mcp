package mail

import (
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAttachmentsFromStructure(t *testing.T) {
	attached := &imap.BodyStructureSinglePartExt{Disposition: &imap.BodyStructureDisposition{Value: "Attachment"}}
	file := &imap.BodyStructureSinglePart{
		Type: "TEXT", Subtype: "PLAIN", Params: map[string]string{"name": "note.txt"}, Size: 17, Extended: attached,
	}
	group := &imap.BodyStructureMultiPart{
		Subtype: "mixed", Children: []imap.BodyStructure{file},
		Extended: &imap.BodyStructureMultiPartExt{Disposition: &imap.BodyStructureDisposition{
			Value: "attachment", Params: map[string]string{"filename": "bundle"},
		}},
	}
	structure := &imap.BodyStructureMultiPart{Subtype: "mixed", Children: []imap.BodyStructure{
		&imap.BodyStructureSinglePart{Type: "image", Subtype: "png", Extended: &imap.BodyStructureSinglePartExt{
			Disposition: &imap.BodyStructureDisposition{Value: "inline", Params: map[string]string{"filename": "logo.png"}},
		}},
		&imap.BodyStructureSinglePart{Type: "text", Subtype: "plain", Params: map[string]string{"name": "body.txt"}},
		&imap.BodyStructureMultiPart{Subtype: "mixed", Children: []imap.BodyStructure{file, group}},
		&imap.BodyStructureSinglePart{Type: "application", Subtype: "octet-stream", Extended: attached},
	}}

	items, truncated := attachmentsFromStructure(structure)
	assert.False(t, truncated)
	assert.Equal(t, []Attachment{
		{Filename: "note.txt", MediaType: "text/plain", EncodedSizeBytes: 17},
		{Filename: "bundle", MediaType: "multipart/mixed"},
		{MediaType: "application/octet-stream"},
	}, items)
}

func TestAttachmentFieldLimits(t *testing.T) {
	prefix := strings.Repeat("a", MaxAttachmentFieldBytes-1)
	structure := &imap.BodyStructureMultiPart{Subtype: "mixed", Children: []imap.BodyStructure{
		&imap.BodyStructureSinglePart{Type: "text", Subtype: "plain", Extended: &imap.BodyStructureSinglePartExt{
			Disposition: &imap.BodyStructureDisposition{Value: "attachment", Params: map[string]string{"filename": prefix + "é"}},
		}},
		&imap.BodyStructureMultiPart{Subtype: prefix, Extended: &imap.BodyStructureMultiPartExt{
			Disposition: &imap.BodyStructureDisposition{Value: "attachment"}, Params: map[string]string{"name": prefix + "b"},
		}},
	}}

	items, truncated := attachmentsFromStructure(structure)
	assert.False(t, truncated)
	assert.Equal(t, []Attachment{
		{Filename: prefix, FilenameTruncated: true, MediaType: "text/plain"},
		{Filename: prefix + "b", MediaType: ("multipart/" + prefix)[:MaxAttachmentFieldBytes], MediaTypeTruncated: true},
	}, items)
}

func TestAttachmentListLimit(t *testing.T) {
	attached := &imap.BodyStructureSinglePartExt{Disposition: &imap.BodyStructureDisposition{Value: "attachment"}}
	structure := &imap.BodyStructureMultiPart{Subtype: "mixed"}
	for i := range MaxAttachments {
		structure.Children = append(structure.Children, &imap.BodyStructureSinglePart{
			Type: "text", Subtype: "plain", Size: uint32(i + 1), Extended: attached,
		})
	}
	structure.Children = append(structure.Children, &imap.BodyStructureSinglePart{Type: "text", Subtype: "plain"})
	full, truncated := attachmentsFromStructure(structure)
	require.Len(t, full, 25)
	assert.False(t, truncated)

	structure.Children = append(structure.Children, &imap.BodyStructureSinglePart{Type: "image", Subtype: "jpeg", Extended: attached})
	limited, truncated := attachmentsFromStructure(structure)
	assert.True(t, truncated)
	assert.Equal(t, full, limited)
}
