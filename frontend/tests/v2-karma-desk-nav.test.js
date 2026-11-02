// The Karma desk's system administrator (Pratik) signs in to a consultant org
// with the administration workspace. The register and layout builder must be
// in the menu near the top, not below copied Work/Prepare/Records groups.
import {describe, expect, it} from 'vitest';
import {session} from '../src/v2/api.js';
import {sidebar} from '../src/v2/nav.js';

// /me for pratik@karmamgmt.com from the local backend (platform_admin, org_karma_desk).
const CAPS = ["access.manage", "activity.read", "admin.dashboard", "advisory.read", "advisory.request", "alerts.configure", "alerts.outbox", "alerts.read", "alerts.run", "applicability.read", "approval.decide", "approval.read", "approval.request", "assignment.read", "assignment.write", "audit.platform", "audit.read", "billing.manage", "billing.manage_platform", "billing.read", "changelog.read", "client.handoff", "client.manage", "client.read", "collection.read", "collection.respond", "collection.write", "configuration.read", "configuration.write", "content.read", "content.write", "context.set", "contract.read", "contract.write", "dataset.delete", "delivery.read", "delivery.revoke", "delivery.send", "evidence.write", "fact.read", "fact.write", "insights.configure", "insights.read", "insights.run", "inspection.read", "job.read", "layout.read", "layout.write", "location.manage", "location.read", "mapping.read", "mapping.write", "notifications.ack", "obligation.read", "operations.manage", "operations.read", "organization.manage", "organization.read", "output.create", "output.read", "pack.lock", "policy.write", "pricing.read", "pricing.write", "privacy.manage", "release.check", "release.publish", "release.read", "release.review", "repository.read", "return.read", "return.write", "rule.read", "rule.write", "run.read", "sandbox.read", "sandbox.run", "scope.manage", "scope.request", "scope.review", "service.manage", "service.read", "service.request", "service.work", "source.read", "source.write", "support.access", "support.grant", "task.manage", "task.read", "task.write", "tenant.create", "validation.read", "validation.run", "workspace.read"];

function as(role, workspace, caps) {
  session.user = {id: 'usr_me', name: role, email: role + '@x'}; session.csrf = 't';
  session.org = {id: 'org_karma_desk', name: 'Karma Management', kind: 'consultant'};
  session.access = {role, role_label: role, workspace, org_kind: 'consultant', capabilities: caps, location_ids: []};
}

describe('Karma desk menu', () => {
  it('shows the register and layout builder right after the administration menu', () => {
    as('platform_admin', 'administration', CAPS);
    const groups = sidebar.value;
    const author = groups.findIndex(g => g.id === 'author');
    expect(author).toBeGreaterThan(-1);
    expect(groups[author].items.map(i => i.id)).toContain('GOV01');
    expect(groups[author].items.map(i => i.id)).toContain('ADM-LIB-01');
    expect(groups.findIndex(g => g.id === 'portfolio')).toBeGreaterThan(author);
  });
  it('does not repeat a group with the same items', () => {
    as('platform_admin', 'administration', CAPS);
    const sigs = sidebar.value.map(g => g.id + '|' + g.items.map(i => i.id).join(','));
    expect(new Set(sigs).size).toBe(sigs.length);
  });
  it('a consultant admin without layout.read sees no builder', () => {
    as('consultant_admin', 'consultant', CAPS.filter(c => !c.startsWith('layout.')));
    expect(sidebar.value.flatMap(g => g.items).some(i => i.id === 'GOV01')).toBe(false);
  });
});
