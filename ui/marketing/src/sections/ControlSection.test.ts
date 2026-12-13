import { mount } from '@vue/test-utils';
import { afterAll, describe, expect, it } from 'vite-plus/test';
import { en } from '../content/en';
import ControlSection from './ControlSection.vue';

describe('ControlSection', () => {
  const w = mount(ControlSection, { props: { copy: en.control, mocks: en.mocks, pauseLabel: 'Pause', playLabel: 'Play' } });

  afterAll(() => w.unmount());

  it('puts the pause button in the title row, beside the h2', () => {
    const button = w.find('button[aria-label="Pause"]');
    const row = button.element.parentElement!;
    expect(row.querySelector('h2')).not.toBeNull();
    expect(button.element.closest('[role="img"]')).toBeNull();
    expect(button.classes()).not.toContain('absolute');
  });

  it('shows each picture first, then its h3 and body below it, with no card box', () => {
    const articles = w.findAll('article');
    expect(articles).toHaveLength(2);
    for (const article of articles) {
      expect(article.classes()).not.toContain('card');
      const picture = article.find('[role="img"]').element;
      const h3 = article.find('h3').element;
      expect(picture.compareDocumentPosition(h3) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
      expect(picture.contains(h3)).toBe(false);
    }
    expect(articles.map(a => a.find('h3').text())).toEqual([en.control.approvals.title, en.control.spend.title]);
  });
});
