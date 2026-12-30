const assert = require('node:assert/strict');
const test = require('node:test');
const check = require('./contribution-policy.cjs');

const before = '2026-01-01T00:00:00Z';
const opened = '2026-01-02T00:00:00Z';
const after = '2026-01-03T00:00:00Z';
const owner = { id: 1 };
const author = { id: 2 };
const label = { name: 'approved-for-pr' };
const repo = { owner: 'owner', repo: 'mail' };
const repository = { owner, url: 'https://api.github.com/repos/owner/mail', html_url: 'https://github.com/owner/mail' };

function fixture() {
  const pr = { user: author, number: 9, created_at: opened, state: 'open', body: 'Issue: #5\r\n\r\nDetails' };
  const issue = { number: 5, repository_url: repository.url, state: 'open', labels: [label], assignees: [author] };
  const events = [
    { event: 'assigned', created_at: before, assignee: author, assigner: owner },
    { event: 'labeled', created_at: before, label, actor: owner },
  ];
  const writes = [];
  const failures = [];
  const context = { repo, payload: { repository, pull_request: pr, sender: owner } };
  const core = { setFailed: message => failures.push(message) };
  const github = {
    rest: {
      issues: {
        async get(params) {
          assert.deepEqual(params, { ...repo, issue_number: 5 });
          return { data: issue };
        },
        listEvents() {},
        async createComment(params) { writes.push(params); },
      },
      pulls: {
        async get() { return { data: pr }; },
        async update(params) { writes.push(params); },
      },
    },
    async paginate(method, params) {
      assert.equal(method, github.rest.issues.listEvents);
      assert.deepEqual(params, { ...repo, issue_number: 5, per_page: 100 });
      return events;
    },
  };
  return { pr, issue, events, github, writes, failures, run: () => check({ github, context, core }) };
}

for (const [name, setup] of [
  ['prior approval and assignment', () => {}],
  ['owner PR without issue', ({ pr }) => { pr.user = owner; pr.body = null; }],
  ['later unrelated activity', ({ events }) => events.push({ event: 'assigned', assignee: owner, created_at: after })],
  ['link corrected while queued', ({ pr, github }) => {
    github.rest.pulls.get = async () => ({ data: { ...pr, body: 'Issue: #5' } });
    pr.body = null;
  }],
  ['already closed', ({ pr }) => { pr.state = 'closed'; pr.body = null; }],
]) {
  test(`leaves alone: ${name}`, async () => {
    const f = fixture();
    setup(f);
    await f.run();
    assert.deepEqual(f.failures, []);
    assert.deepEqual(f.writes, []);
  });
}

for (const [name, setup] of [
  ['no link even when the owner edited the PR', ({ pr }) => { pr.body = null; }],
  ['link to another repository', ({ pr }) => { pr.body = 'Issue: other/mail#5'; }],
  ['transferred issue', ({ issue }) => { issue.repository_url = 'https://api.github.com/repos/other/mail'; }],
  ['another PR', ({ issue }) => { issue.pull_request = {}; }],
  ['closed issue', ({ issue }) => { issue.state = 'closed'; }],
  ['assigned to somebody else', ({ issue }) => { issue.assignees = [owner]; }],
  ['missing label', ({ issue }) => { issue.labels = []; }],
  ['self assignment', ({ events }) => { events[0].assigner = author; }],
  ['label added by another user', ({ events }) => { events[1].actor = author; }],
  ['assignment after PR creation', ({ events }) => { events[0].created_at = after; }],
  ['reapproval after PR creation', ({ events }) => events.unshift({ ...events[1], created_at: after })],
]) {
  test(`explains then closes: ${name}`, async () => {
    const f = fixture();
    setup(f);
    await f.run();
    assert.deepEqual(f.failures, []);
    assert.equal(f.writes.length, 2);
    const { body, ...target } = f.writes[0];
    assert.deepEqual(target, { ...repo, issue_number: 9 });
    assert.match(body, /CONTRIBUTING\.md/);
    assert.deepEqual(f.writes[1], { ...repo, pull_number: 9, state: 'closed' });
  });
}

for (const [name, setup] of [
  ['issue lookup failed', ({ github }) => { github.rest.issues.get = async () => { throw new Error('unavailable'); }; }],
  ['partial issue data', ({ issue }) => { delete issue.state; }],
  ['partial PR data', ({ pr }) => { delete pr.body; }],
  ['missing history', ({ events }) => events.pop()],
  ['inconsistent activity', ({ events }) => events.push({ ...events[0], event: 'unassigned', created_at: after })],
  ['unreadable timestamp', ({ events }) => { delete events[0].created_at; }],
  ['event lookup failed', ({ github }) => { github.paginate = async () => { throw new Error('unavailable'); }; }],
  ['unknown actor', ({ events }) => { delete events[1].actor; }],
  ['ambiguous chronology', ({ events }) => { events[1].created_at = opened; }],
  ['comment failed', ({ pr, github }) => {
    pr.body = null;
    github.rest.issues.createComment = async () => { throw new Error('unavailable'); };
  }],
]) {
  test(`requires manual review: ${name}`, async () => {
    const f = fixture();
    setup(f);
    await f.run();
    assert.match(f.failures[0], /Manual review/);
    assert.deepEqual(f.writes, []);
  });
}
