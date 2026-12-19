import type { Column } from './types';
// @vitest-environment happy-dom
import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import DataTable from './DataTable.vue';

describe('dataTable fixed layout', () => {
  it('lays out a fixed table and gives a column its width on header and cells', () => {
    const w = mount(DataTable, {
      props: { fixed: true, caption: 'Users', rowKey: 'id' as never, rows: [{ id: 'a', status: 'Active' }], columns: [{ key: 'id', label: 'ID' }, { key: 'status', label: 'Status', width: 'w-32' }] as Column[] },
    });
    expect(w.get('table').classes()).toContain('table-fixed');
    expect(w.findAll('th')[1]!.classes()).toContain('w-32');
    expect(w.findAll('tbody td')[1]!.classes()).toContain('w-32');
    expect(mount(DataTable, { props: { caption: 'x', rowKey: 'id' as never, rows: [] as { id: string }[], columns: [] as Column[] } }).find('table').classes()).not.toContain('table-fixed');
  });
});
