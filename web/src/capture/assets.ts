// The files a captured page points at. Each gets a placeholder that Go replaces with its path.

export interface Asset {
  token: string;
  url: string;
}

export class Assets {
  readonly list: Asset[] = [];
  readonly #tokens = new Map<string, string>();
  readonly #base: string;

  /** `base` is the address of the page, empty when it has none. */
  constructor(base: string) {
    this.#base = /^https?:/.test(base) ? base : '';
  }

  /** The placeholder of a url written in a page or a style sheet. */
  add(written: string, from = ''): string {
    const url = this.absolute(written, from);
    let token = this.#tokens.get(url);
    if (token === undefined) {
      token = `oac-asset-${String(this.list.length)}.`;
      this.#tokens.set(url, token);
      this.list.push({ token, url });
    }
    return token;
  }

  absolute(written: string, from = ''): string {
    const base = from || this.#base;
    if (base === '' || written.startsWith('data:')) return written;
    try {
      return new URL(written, base).href;
    } catch {
      return written;
    }
  }
}
