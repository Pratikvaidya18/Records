import {describe, expect, it} from 'vitest';
import {mount} from '@vue/test-utils';
import {nextTick, reactive} from 'vue';
import GovCanvasEditor from '../src/v2/components/gov/GovCanvasEditor.vue';
import {autoLayout, columnOrder, moveBlock, orderColumns, outOfBounds, overlaps, paperSize, relayColumns, resizeBlock, snap, syncColumns} from '../src/v2/components/gov/canvasModel.js';

const entry = () => ({form_code: 'Form XIII', title: 'Register of wages', act: 'Minimum Wages Act', rule_ref: 'Rule 26', orientation: 'landscape',
  footer_lines: ['Signature of employer'], header_fields: [{label: 'Name of the establishment', binding: 'loc.name'}, {label: 'Registration number', binding: 'loc.registrations.se'}],
  columns: [{key: 'c01', label: 'Sl. No.'}, {key: 'c02', label: 'Name of employee'}, {key: 'c03', label: 'Net wages paid'}]});

describe('canvas model', () => {
  it('auto layout places header blocks, every column in order and the signature on the sheet', () => {
    const c = autoLayout(entry());
    expect(paperSize(c)).toEqual([297, 210]);
    expect(c.blocks.map(b => b.kind)).toEqual(['title', 'act_rule', 'establishment', 'period', 'column', 'column', 'column', 'signature']);
    expect(columnOrder(c)).toEqual(['c01', 'c02', 'c03']);
    expect(outOfBounds(c)).toEqual([]);
    expect(overlaps(c)).toEqual([]);
    const strip = c.blocks.filter(b => b.kind === 'column');
    expect(strip.at(-1).x + strip.at(-1).w).toBeCloseTo(287, 0);
    expect(paperSize({paper: 'Letter', orientation: 'portrait'})).toEqual([215.9, 279.4]);
  });
  it('snaps, moves within the sheet and resizes from every handle with a minimum size', () => {
    expect(snap(12.4, 5)).toBe(10); expect(snap(12.6, 5)).toBe(15); expect(snap(12.36, 5, false)).toBe(12.4);
    const c = autoLayout(entry());
    const t = c.blocks[0];
    moveBlock(c, 'title', 1000, 1000);
    expect(t.x + t.w).toBeLessThanOrEqual(297); expect(t.y + t.h).toBeLessThanOrEqual(210);
    moveBlock(c, 'title', -5000, -5000);
    expect([t.x, t.y]).toEqual([0, 0]);
    const from = {x: 20, y: 20, w: 50, h: 20};
    resizeBlock(c, 'title', 'se', 10, 5, from); expect([t.x, t.y, t.w, t.h]).toEqual([20, 20, 60, 25]);
    resizeBlock(c, 'title', 'nw', 10, 10, from); expect([t.x, t.y, t.w, t.h]).toEqual([30, 30, 40, 10]);
    resizeBlock(c, 'title', 'w', 100, 0, from); expect(t.w).toBeGreaterThanOrEqual(4); expect(t.x + t.w).toBe(70);
    resizeBlock(c, 'title', 'n', 0, -100, from); expect(t.y).toBe(0);
    resizeBlock(c, 'title', 'e', 1000, 0, from); expect(t.x + t.w).toBeLessThanOrEqual(297);
  });
  it('keeps structured order and canvas positions in sync both ways', () => {
    const e = entry();
    const c = autoLayout(e);
    // drag the last column to the far left: the structured order follows
    moveBlock(c, 'col-c03', -500, 0);
    expect(columnOrder(c)).toEqual(['c03', 'c01', 'c02']);
    expect(orderColumns(e.columns, c).map(x => x.key)).toEqual(['c03', 'c01', 'c02']);
    // structured reorder relays the strip in that order, keeping widths
    const widths = Object.fromEntries(c.blocks.filter(b => b.kind === 'column').map(b => [b.ref, b.w]));
    relayColumns(c, [e.columns[1], e.columns[0], e.columns[2]]);
    expect(columnOrder(c)).toEqual(['c02', 'c01', 'c03']);
    for (const b of c.blocks.filter(b => b.kind === 'column')) expect(b.w).toBe(widths[b.ref]);
    // new and removed columns
    syncColumns(c, [...e.columns.slice(1), {key: 'c09', label: 'Remarks'}]);
    expect(c.blocks.some(b => b.ref === 'c01')).toBe(false);
    const added = c.blocks.find(b => b.ref === 'c09');
    expect(added.label).toBe('Remarks'); expect(added.x + added.w).toBeLessThanOrEqual(297);
  });
  it('reports overlaps and off-sheet blocks', () => {
    const c = autoLayout(entry());
    c.blocks[1].y = c.blocks[0].y;
    expect(overlaps(c)).toContainEqual(['title', 'act_rule']);
    c.blocks[2].x = 290;
    expect(outOfBounds(c)).toContain('establishment');
  });
});

const down = async (wr, x, y) => { wr.element.dispatchEvent(new MouseEvent('pointerdown', {clientX: x, clientY: y, bubbles: true, cancelable: true})); await nextTick(); };

describe('GovCanvasEditor', () => {
  const setup = () => {
    const e = reactive(entry());
    e.canvas = autoLayout(e);
    const w = mount(GovCanvasEditor, {props: {canvas: e.canvas, entry: e}, attachTo: document.body});
    return {e, w};
  };
  const fire = (type, x, y) => window.dispatchEvent(new MouseEvent(type, {clientX: x, clientY: y}));

  it('drags a block to move it with snap and shows the live coordinates', async () => {
    const {e, w} = setup();
    const scale = 760 / 297;
    const t = e.canvas.blocks.find(b => b.id === 'title');
    const x0 = t.x, y0 = t.y;
    await down(w.find('[data-block="title"]'), 100, 100);
    fire('pointermove', 100 + 20 * scale, 100 + 10 * scale);
    fire('pointerup', 0, 0);
    await nextTick();
    expect(t.x).toBe(snap(x0 + 20, 5)); expect(t.y).toBe(snap(y0 + 10, 5));
    expect(w.find('[data-testid="canvas-readout"]').text()).toContain('Form XIII');
    expect(w.find('[aria-label="Block x"]').element.value).toBe(String(t.x));
    w.unmount();
  });
  it('resizes from a corner handle, toggles snap and resets to the automatic layout', async () => {
    const {e, w} = setup();
    const scale = 760 / 297;
    await down(w.find('[data-block="signature"]'), 0, 0);
    fire('pointerup', 0, 0);
    await nextTick();
    const s = e.canvas.blocks.find(b => b.id === 'signature');
    const w0 = s.w;
    await down(w.find('[data-block="signature"] [data-handle="w"]'), 300, 300);
    fire('pointermove', 300 - 21 * scale, 300);
    fire('pointerup', 0, 0);
    await nextTick();
    expect(s.w).toBeGreaterThan(w0 + 15);
    await w.find('[aria-label="Snap to grid"]').setValue(false);
    expect(e.canvas.snap).toBe(false);
    await w.find('[aria-label="Block w"]').setValue('33.3');
    await w.find('[aria-label="Block w"]').trigger('change');
    expect(s.w).toBe(33.3);
    await w.find('[data-testid="canvas-reset"]').trigger('click');
    expect(e.canvas.blocks.find(b => b.id === 'signature').w).not.toBe(33.3);
    expect(columnOrder(e.canvas)).toEqual(['c01', 'c02', 'c03']);
    w.unmount();
  });
  it('moves the selected block with arrow keys and adds missing header blocks', async () => {
    const {e, w} = setup();
    const t = e.canvas.blocks.find(b => b.id === 'period');
    const x0 = t.x;
    await w.find('[data-block="period"]').trigger('keydown', {key: 'ArrowLeft'});
    expect(t.x).toBe(snap(x0 - 5, 5));
    const add = w.findAll('button').find(b => b.text().includes('Registration number'));
    await add.trigger('click');
    expect(e.canvas.blocks.some(b => b.kind === 'header_field' && b.ref === 'loc.registrations.se')).toBe(true);
    w.unmount();
  });
  it('is read-only when disabled', async () => {
    const e = reactive(entry()); e.canvas = autoLayout(e);
    const w = mount(GovCanvasEditor, {props: {canvas: e.canvas, entry: e, disabled: true}});
    const t = e.canvas.blocks[0]; const x0 = t.x;
    await down(w.find('[data-block="title"]'), 0, 0);
    window.dispatchEvent(new MouseEvent('pointermove', {clientX: 300, clientY: 0}));
    expect(t.x).toBe(x0);
    w.unmount();
  });
});
