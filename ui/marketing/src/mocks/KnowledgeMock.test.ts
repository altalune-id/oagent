import { mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it } from 'vite-plus/test';
import { nextTick } from 'vue';
import { removeIntersectionObserver } from '../shared/testing/fakes';
import KnowledgeMock from './KnowledgeMock.vue';
import { knowledgeCopyEn as copy } from './samples';

describe('KnowledgeMock', () => {
  let restore: () => void;

  beforeEach(() => {
    restore = removeIntersectionObserver();
  });

  afterEach(() => restore());

  it('keeps every row ready without an observer', async () => {
    const w = mount(KnowledgeMock, { props: { copy } });
    await nextTick();
    expect(w.attributes('data-inview')).toBeUndefined();
    const rows = w.findAll('.knowledge-row');
    expect(rows).toHaveLength(copy.sources.length);
    rows.forEach((row, i) => {
      expect(row.text()).toContain(copy.sources[i]!.name);
      expect(row.find('.knowledge-reading').text()).toBe(copy.reading);
      expect(row.find('.knowledge-ready').text()).toBe(copy.ready);
      expect(row.attributes('style')).toContain(`--i: ${i}`);
    });
  });
});
