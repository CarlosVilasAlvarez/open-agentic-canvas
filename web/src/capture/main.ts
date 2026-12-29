// Injected into a page to turn it into a board and to read the elements of a page that is compared
// with a design.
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
