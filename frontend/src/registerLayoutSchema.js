// Declarative layout metadata only. There is deliberately no expression parser,
// formula evaluator, real employee dataset or statutory calculation engine here.
export const SCHEMA = 'register-layout-v1';
export const clone = value => JSON.parse(JSON.stringify(value));
export const TYPES = ['text', 'date', 'decimal'];
export const LANGUAGES = [{key:'en',label:'English'}, {key:'kn',label:'Kannada'}, {key:'hi',label:'Hindi'}];
const controls = /[\u0000-\u001f\u007f-\u009f]/u;
const validText = (value, max=200, required=true) => typeof value==='string' && (!required || value.trim().length>0) && [...value].length<=max && !controls.test(value);
export function validDate(value) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return false;
  const date = new Date(value+'T00:00:00Z');
  return Number.isFinite(date.getTime()) && date.getUTCFullYear()>=1 && date.toISOString().slice(0,10)===value;
}
export function newDraft(entry, starter=null) {
  return {schema_version:SCHEMA,catalogue_id:entry.id,title:entry.title,language:'en',intended_scope:'client',effective_from:'',effective_to:'',headings:starter?clone(starter.headings):[{id:'heading-1',label:entry.title}],columns:starter?clone(starter.columns):[{id:'column-1',label:'Employee name',type:'text',field:'',total:'none',unit:''}],origin:starter?{kind:'starter',id:starter.id,version:starter.version}:{kind:'blank',id:'',version:0},notes:''};
}
export function nextId(items,prefix) { let n=1; while(items.some(i=>i.id===`${prefix}-${n}`))n++;return `${prefix}-${n}`; }
export function moveItem(items,index,delta) { const to=index+delta;if(index<0||to<0||index>=items.length||to>=items.length)return;items.splice(to,0,items.splice(index,1)[0]); }
export function validateDraft(draft,catalogue,{review=false}={}) {
  const errors=[];
  if(!draft || draft.schema_version!==SCHEMA)return ['Unsupported layout schema.'];
  if(!catalogue?.entries?.some(e=>e.id===draft.catalogue_id))errors.push('Choose a catalogue entry.');
  if(!validText(draft.title))errors.push('Title needs 1–200 characters, without control characters.');
  if(!LANGUAGES.some(l=>l.key===draft.language))errors.push('Choose a supported language.');
  if(!['client','global_candidate'].includes(draft.intended_scope))errors.push('Choose an intended scope.');
  if((review&&!draft.effective_from)||(draft.effective_from&&!validDate(draft.effective_from)))errors.push('Review requires a valid effective-from date.');
  if(draft.effective_to&&(!validDate(draft.effective_to)||!draft.effective_from||draft.effective_to<draft.effective_from))errors.push('Effective-to must be on or after effective-from.');
  if(!validText(draft.notes,2000,false))errors.push('Notes must be at most 2,000 characters without control characters.');
  const ids=new Set();
  for(const [key,min,max] of [['headings',1,12],['columns',1,64]]){
    const items=draft[key];
    if(!Array.isArray(items)||items.length<min||items.length>max){errors.push(`Use ${min}–${max} ${key}.`);continue;}
    for(const [index,item] of items.entries()){
      if(!/^[A-Za-z0-9_-]{1,64}$/.test(item.id)||ids.has(item.id))errors.push('Heading and column IDs must be distinct valid identifiers.');
      ids.add(item.id);
      if(!validText(item.label))errors.push(`${key==='columns'?'Column':'Heading'} ${index+1} needs a label of 1–200 characters.`);
      if(key==='headings')continue;
      const field=catalogue?.fields?.find(f=>f.key===item.field);
      if(!TYPES.includes(item.type))errors.push(`Column ${index+1} has an unsupported type.`);
      if(!['none','sum','count'].includes(item.total))errors.push(`Column ${index+1} has an unsupported total.`);
      if(!['','INR','days','count'].includes(item.unit))errors.push(`Column ${index+1} has an unsupported unit.`);
      if(item.type!=='decimal'&&item.unit!=='')errors.push(`Column ${index+1} needs a decimal type before declaring a numeric unit.`);
      if(item.field&&!field)errors.push(`Column ${index+1} maps an unsupported internal field.`);
      if(field&&(item.type!==field.type||item.unit!==field.unit))errors.push(`Column ${index+1} type and unit must match ${field.label}.`);
      if(!field&&item.total!=='none')errors.push(`Map column ${index+1} before choosing a total.`);
      if(item.total==='sum'&&(!field?.allow_sum||item.type!=='decimal'||!item.unit))errors.push(`Column ${index+1} cannot be summed; use a compatible numeric field and explicit unit.`);
      if(review&&!item.field)errors.push(`Map column ${index+1} to an internal field before requesting review.`);
    }
  }
  if(!draft.origin||!['blank','starter','draft'].includes(draft.origin.kind))errors.push('Unsupported layout origin.');
  return [...new Set(errors)];
}
export function setColumnField(column,key,fields) {
  const field=fields.find(f=>f.key===key);column.field=key;
  if(field){column.type=field.type;column.unit=field.unit;if(column.total==='sum'&&!field.allow_sum)column.total='none';}
  else { column.unit='';column.total='none'; }
}
export function syntheticSamples(fields) {
  const fixed={employee_id:['SYNTH-001','SYNTH-002'],employee_name:['Synthetic person A','Synthetic person B'],establishment:['Synthetic site','Synthetic site'],period:['2026-09','2026-09'],currency:['INR','INR'],money_scale:['2','2'],employee_register_reference:['DEMO-1','DEMO-2'],designation:['Synthetic role','Synthetic role'],remarks:['Synthetic example','Synthetic example']};
  return [0,1].map(i=>Object.fromEntries(fields.map(f=>[f.key,fixed[f.key]?.[i]??(f.type==='date'?'2026-09-01':f.type==='decimal'?(f.unit==='days'?(i?'20.50':'21.00'):(i?'200.25':'100.10')):'Synthetic sample')])));
}
// Integer minor units keep totals exact and bound memory/CPU. Preview only.
export function decimalMinor(value) {
  if(typeof value!=='string'||!/^[-]?\d{1,12}(?:\.\d{1,2})?$/.test(value))throw Error('Use a synthetic number with up to 12 digits and 2 decimal places.');
  const negative=value.startsWith('-'), [whole,fraction='']=value.replace(/^-/,'').split('.');
  return (BigInt(whole)*100n+BigInt(fraction.padEnd(2,'0')))*(negative?-1n:1n);
}
export function decimalText(value) { const sign=value<0n?'-':'';const n=value<0n?-value:value;return sign+String(n/100n)+'.'+String(n%100n).padStart(2,'0'); }
export function makePreview(draft,catalogue,samples) {
  const errors=validateDraft(draft,catalogue);if(errors.length)throw Error(errors.join(' '));
  if(!Array.isArray(samples)||samples.length!==2)throw Error('This preview uses exactly two synthetic rows.');
  const rows=samples.map(sample=>draft.columns.map(column=>{
    if(!column.field)return 'Unmapped';
    const value=sample[column.field];if(column.type==='decimal')decimalMinor(value);
    return String(value??'');
  }));
  const totals=draft.columns.map((column,i)=>column.total==='none'?'':column.total==='count'?`${rows.filter(row=>row[i]!=='').length} rows`:decimalText(samples.reduce((n,sample)=>n+decimalMinor(sample[column.field]),0n))+' '+column.unit);
  return {rows,totals,heading:clone(draft.headings),columns:clone(draft.columns),title:draft.title,language:draft.language};
}
