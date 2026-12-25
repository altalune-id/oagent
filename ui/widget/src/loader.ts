import { start } from './frame/loader';

start(document.currentScript as HTMLScriptElement | null);
