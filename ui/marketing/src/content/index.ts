import type { Locale } from '../site';
import type { SiteCopy } from './types';
import { en } from './en';
import { id } from './id';

export type { SiteCopy } from './types';

export const copy: Record<Locale, SiteCopy> = { en, id };
