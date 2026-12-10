// Pratik, 10 Dec 2026: the Karma vertical head has complete administrator
// rights, the same as the system administrator. The backend gives both roles
// the same capabilities; the menu and the help centre must not hold anything
// back from the vertical head by role name.
import {describe, expect, it} from 'vitest';
import {session} from '../src/v2/api.js';
import {sidebar} from '../src/v2/nav.js';
import {MANUALS, seesAllManuals} from '../src/v2/help/library.js';

// The capabilities /me returns for the system administrator on the Karma desk.
const CAPS = ["access.manage", "activity.read", "admin.dashboard", "advisory.read", "alerts.read", "applicability.read", "approval.read", "audit.platform", "audit.read", "billing.manage", "billing.read", "changelog.read", "client.handoff", "client.manage", "client.read", "collection.read", "configuration.read", "configuration.write", "content.read", "content.write", "dataset.delete", "fact.read", "inspection.read", "job.read", "layout.read", "layout.write", "location.manage", "location.read", "mapping.read", "mapping.write", "obligation.read", "operations.manage", "operations.read", "organization.manage", "organization.read", "output.create", "output.read", "pricing.read", "pricing.write", "privacy.manage", "release.check", "release.publish", "release.read", "release.review", "repository.read", "return.read", "return.write", "rule.read", "rule.write", "run.read", "service.manage", "service.read", "source.read", "source.write", "support.access", "support.grant", "tenant.create", "validation.read", "validation.run", "workspace.read"];

function as(role, workspace) {
  session.user = {id: 'usr_me', name: role, email: role + '@x'}; session.csrf = 't';
  session.org = {id: 'org_karma_desk', name: 'Karma Management', kind: 'consultant'};
  session.access = {role, role_label: role, workspace, org_kind: 'consultant', capabilities: CAPS, location_ids: []};
}
const items = () => sidebar.value.flatMap(g => g.items.map(i => i.id)).sort();

describe('vertical head has full admin rights', () => {
  it('sees every screen the system administrator sees when both hold the same capabilities', () => {
    as('platform_admin', 'administration');
    const admin = items();
    as('karma_vertical_head', 'consultant');
    const head = items();
    expect(head).toContain('GOV01');
    expect(head).toContain('ADM-LIB-01');
    // the vertical head's own consultant desk adds screens; none is held back
    expect(admin.filter(id => !head.includes(id))).toEqual([]);
  });
  it('opens every manual, as the system administrator does', () => {
    expect(seesAllManuals('platform_admin')).toBe(true);
    expect(seesAllManuals('karma_vertical_head')).toBe(true);
    expect(seesAllManuals('consultant_admin')).toBe(false);
    expect(MANUALS.some(m => m.roles.includes('karma_vertical_head'))).toBe(true);
  });
});
