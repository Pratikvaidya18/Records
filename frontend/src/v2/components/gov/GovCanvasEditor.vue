<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Register Editor visual canvas: drag blocks to move them, drag an edge or
// corner to resize, snap to a millimetre grid, reset to the automatic layout.
// Positions (mm) are saved on draft.entry.canvas and drive the PDF preview.
import {computed, onBeforeUnmount, ref} from 'vue';
import {HEADER_KINDS, PAPERS, autoLayout, findBlock, moveBlock, overlaps, outOfBounds, paperSize, resizeBlock} from './canvasModel.js';

const props = defineProps({canvas: {type: Object, required: true}, entry: {type: Object, required: true}, disabled: {type: Boolean, default: false}});
const emit = defineEmits(['reset']);
const HANDLES = ['nw', 'n', 'ne', 'e', 'se', 's', 'sw', 'w'];
const VIEW_W = 760; // px of the sheet on screen
const sheet = computed(() => paperSize(props.canvas));
const scale = computed(() => VIEW_W / sheet.value[0]); // px per mm
const selected = ref('');
const sel = computed(() => findBlock(props.canvas, selected.value));
const bad = computed(() => new Set(outOfBounds(props.canvas)));
const clash = computed(() => new Set(overlaps(props.canvas).flat()));
const gridPx = computed(() => (props.canvas.grid_mm || 5) * scale.value);
const missingHeaders = computed(() => (props.entry.header_fields || []).filter(h => h.binding && !props.canvas.blocks.some(b => b.kind === 'header_field' && b.ref === h.binding)));
const missingKinds = computed(() => HEADER_KINDS.filter(([k]) => !props.canvas.blocks.some(b => b.kind === k)));
let drag = null;

function style(b) {
  const s = scale.value;
  return {left: b.x * s + 'px', top: b.y * s + 'px', width: b.w * s + 'px', height: b.h * s + 'px'};
}
function text(b) {
  if (b.kind === 'column') return b.label || b.ref;
  if (b.kind === 'title') return [props.entry.form_code, props.entry.title].filter(Boolean).join(' · ') || 'Title';
  if (b.kind === 'act_rule') return [props.entry.act, props.entry.rule_ref].filter(Boolean).join(' · ') || 'Act / Rule';
  if (b.kind === 'signature') return (props.entry.footer_lines || []).join(' · ') || 'Signature / footer';
  return b.label || b.ref || b.kind;
}
function start(e, b, mode) {
  if (props.disabled) return;
  e.preventDefault(); e.stopPropagation();
  selected.value = b.id;
  drag = {id: b.id, mode, x0: e.clientX, y0: e.clientY, from: {x: b.x, y: b.y, w: b.w, h: b.h}};
  window.addEventListener('pointermove', onMove);
  window.addEventListener('pointerup', end);
}
function onMove(e) {
  if (!drag) return;
  const dx = (e.clientX - drag.x0) / scale.value, dy = (e.clientY - drag.y0) / scale.value;
  if (drag.mode === 'move') moveBlock(props.canvas, drag.id, dx, dy, drag.from);
  else resizeBlock(props.canvas, drag.id, drag.mode, dx, dy, drag.from);
}
function end() { drag = null; window.removeEventListener('pointermove', onMove); window.removeEventListener('pointerup', end); }
onBeforeUnmount(end);
function onKey(e, b) {
  if (props.disabled) return;
  const step = props.canvas.snap ? (props.canvas.grid_mm || 5) : 1;
  const d = {ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step]}[e.key];
  if (!d) return;
  e.preventDefault();
  if (e.shiftKey) resizeBlock(props.canvas, b.id, 'se', d[0], d[1]); else moveBlock(props.canvas, b.id, d[0], d[1]);
}
function setNum(k, v) { const b = sel.value; if (!b || props.disabled) return; const n = Number(v); if (Number.isFinite(n)) b[k] = Math.max(k === 'w' || k === 'h' ? 1 : 0, Math.round(n * 10) / 10); }
function addKind(k, label) { const [pw] = sheet.value; props.canvas.blocks.push({id: k, kind: k, label, x: 10, y: 10, w: Math.min(80, pw - 20), h: 10}); selected.value = k; }
function addHeader(h) { const id = 'hf-' + h.binding; props.canvas.blocks.push({id, kind: 'header_field', ref: h.binding, label: h.label, x: 10, y: 10, w: 80, h: 10}); selected.value = id; }
function removeSel() { if (!sel.value || sel.value.kind === 'column') return; props.canvas.blocks.splice(props.canvas.blocks.indexOf(sel.value), 1); selected.value = ''; }
function reset() { const c = autoLayout(props.entry, {paper: props.canvas.paper, orientation: props.canvas.orientation}); props.canvas.blocks.splice(0, props.canvas.blocks.length, ...c.blocks); selected.value = ''; emit('reset'); }
defineExpose({reset, selected});
</script>

<template>
  <div class="gce" data-testid="gov-canvas">
    <div class="gce-bar r-row">
      <label class="r-field"><span>Sheet</span><select v-model="canvas.paper" :disabled="disabled" aria-label="Canvas paper"><option v-for="(v, k) in PAPERS" :key="k" :value="k">{{ k }}</option></select></label>
      <label class="r-field"><span>Orientation</span><select v-model="canvas.orientation" :disabled="disabled" aria-label="Canvas orientation"><option value="landscape">Landscape</option><option value="portrait">Portrait</option></select></label>
      <label class="r-check"><input v-model="canvas.snap" type="checkbox" :disabled="disabled" aria-label="Snap to grid" /> Snap to grid</label>
      <label class="r-field"><span>Grid (mm)</span><select v-model.number="canvas.grid_mm" :disabled="disabled" aria-label="Grid size"><option :value="1">1</option><option :value="2.5">2.5</option><option :value="5">5</option><option :value="10">10</option></select></label>
      <button type="button" class="r-btn r-sm" :disabled="disabled" data-testid="canvas-reset" @click="reset">Reset to automatic layout</button>
    </div>
    <div class="gce-add r-row" v-if="!disabled && (missingKinds.length || missingHeaders.length)">
      <span class="r-small r-muted">Add a block:</span>
      <button v-for="[k, label] in missingKinds" :key="k" type="button" class="r-btn r-sm r-soft" @click="addKind(k, label)">+ {{ label }}</button>
      <button v-for="h in missingHeaders" :key="h.binding" type="button" class="r-btn r-sm r-soft" @click="addHeader(h)">+ {{ h.label }}</button>
    </div>
    <div class="gce-wrap">
      <div class="gce-sheet" :style="{width: sheet[0] * scale + 'px', height: sheet[1] * scale + 'px', backgroundSize: canvas.snap ? gridPx + 'px ' + gridPx + 'px' : 'auto'}" :class="{grid: canvas.snap}" role="application" aria-label="Visual canvas sheet" @pointerdown.self="selected = ''">
        <div class="gce-margin" :style="{inset: (canvas.margin_mm || 10) * scale + 'px'}" aria-hidden="true"></div>
        <div v-for="b in canvas.blocks" :key="b.id" class="gce-block" :class="['k-' + b.kind, {on: selected === b.id, bad: bad.has(b.id), clash: clash.has(b.id)}]" :style="style(b)"
             tabindex="0" role="button" :aria-label="b.kind + ' ' + text(b) + ' at ' + b.x + ', ' + b.y + ' mm'" :data-block="b.id"
             @pointerdown="start($event, b, 'move')" @focus="selected = b.id" @keydown="onKey($event, b)">
          <span class="gce-text">{{ text(b) }}</span>
          <template v-if="selected === b.id && !disabled">
            <span v-for="hd in HANDLES" :key="hd" class="gce-h" :class="'h-' + hd" :data-handle="hd" @pointerdown="start($event, b, hd)"></span>
          </template>
        </div>
      </div>
    </div>
    <div class="gce-readout r-row" aria-live="polite" data-testid="canvas-readout">
      <template v-if="sel">
        <strong>{{ text(sel) }}</strong>
        <label v-for="k in ['x', 'y', 'w', 'h']" :key="k" class="r-field gce-num"><span>{{ k.toUpperCase() }} (mm)</span><input :value="sel[k]" type="number" step="0.5" :disabled="disabled" :aria-label="'Block ' + k" @change="setNum(k, $event.target.value)" /></label>
        <button v-if="sel.kind !== 'column' && !disabled" type="button" class="r-btn r-sm r-ghost" @click="removeSel">Remove block</button>
      </template>
      <span v-else class="r-small r-muted">Select a block to see and type its position. Arrow keys move it; Shift + arrows resize it.</span>
      <span v-if="bad.size" class="r-badge r-err">{{ bad.size }} block(s) off the sheet</span>
      <span v-if="clash.size" class="r-badge r-warn">Overlapping header blocks</span>
    </div>
  </div>
</template>

<style scoped>
.gce-wrap{overflow:auto;max-width:100%;padding:8px;background:#eef0f3;border-radius:6px}
.gce-sheet{position:relative;background:#fff;box-shadow:0 1px 4px rgba(0,0,0,.18);touch-action:none;user-select:none}
.gce-sheet.grid{background-image:linear-gradient(to right,#f0f1f4 1px,transparent 1px),linear-gradient(to bottom,#f0f1f4 1px,transparent 1px)}
.gce-margin{position:absolute;border:1px dashed #c9ced6;pointer-events:none}
.gce-block{position:absolute;border:1px solid #8a94a6;background:rgba(232,240,254,.85);font-size:10px;overflow:hidden;cursor:move;padding:1px 3px;box-sizing:border-box}
.gce-block.k-column{background:rgba(255,248,225,.9)}
.gce-block.k-signature{background:rgba(232,245,233,.9)}
.gce-block.on{outline:2px solid #1a73e8;z-index:2;overflow:visible}
.gce-block.clash{border-color:#e37400}
.gce-block.bad{border-color:#d93025;background:rgba(252,232,230,.9)}
.gce-text{display:block;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;pointer-events:none}
.gce-h{position:absolute;width:8px;height:8px;background:#1a73e8;border:1px solid #fff}
.h-nw{left:-5px;top:-5px;cursor:nwse-resize}.h-n{left:calc(50% - 4px);top:-5px;cursor:ns-resize}.h-ne{right:-5px;top:-5px;cursor:nesw-resize}
.h-e{right:-5px;top:calc(50% - 4px);cursor:ew-resize}.h-se{right:-5px;bottom:-5px;cursor:nwse-resize}.h-s{left:calc(50% - 4px);bottom:-5px;cursor:ns-resize}
.h-sw{left:-5px;bottom:-5px;cursor:nesw-resize}.h-w{left:-5px;top:calc(50% - 4px);cursor:ew-resize}
.gce-num input{width:72px}
.gce-bar,.gce-add,.gce-readout{flex-wrap:wrap;gap:8px;margin:8px 0;align-items:flex-end}
</style>
