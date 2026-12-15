// The bundle zip is named by the server (<Client>_<Acts>_<Period>_<bdl....>.zip) and the
// optional combined location PDF is a request flag that is off by default.
import {describe, test, expect} from 'vitest';
import {filenameFromDisposition} from '../src/v2/api.js';
import {buildBundleRequest} from '../src/v2/store.js';

describe('bundle zip file name', () => {
  test('the page saves the zip under the name the server sends', () => {
    const h = "attachment; filename=\"Flexability_Wages-SS-OSH-CLRA_2026-10_bdl5f4e.zip\"; filename*=UTF-8''Flexability_Wages-SS-OSH-CLRA_2026-10_bdl5f4e.zip";
    expect(filenameFromDisposition(h)).toBe('Flexability_Wages-SS-OSH-CLRA_2026-10_bdl5f4e.zip');
  });
  test('an encoded name is decoded; a plain filename works; nothing gives an empty name', () => {
    expect(filenameFromDisposition("attachment; filename*=UTF-8''Caf%C3%A9_Wages_2026-10_bdl0001.zip")).toBe('Café_Wages_2026-10_bdl0001.zip');
    expect(filenameFromDisposition('attachment; filename=records-bundle-bdl_1.zip')).toBe('records-bundle-bdl_1.zip');
    expect(filenameFromDisposition('')).toBe('');
    expect(filenameFromDisposition(null)).toBe('');
  });
});

describe('combined location PDF option', () => {
  const base = {datasetId: 'd', from: '2026-10', to: '2026-10', locationIds: ['l1']};
  test('is not sent by default', () => {
    expect(buildBundleRequest(base)).not.toHaveProperty('combined_location_pdf');
  });
  test('is sent when ticked', () => {
    expect(buildBundleRequest({...base, combinedLocationPdf: true}).combined_location_pdf).toBe(true);
  });
});
