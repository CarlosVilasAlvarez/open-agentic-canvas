import { elements } from './elements.ts';
import { capture } from './page.ts';
import { settle } from './settle.ts';

Object.assign(window, {
  oacCapture: {
    page: async () => {
      await settle();
      return capture();
    },
    settle,
    elements,
  },
});
