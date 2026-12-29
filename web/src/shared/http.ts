/** Undefined when the server does not answer. */
export async function tryFetch(address: string, init?: RequestInit): Promise<Response | undefined> {
  try {
    return await fetch(address, init);
  } catch (error) {
    if (!(error instanceof TypeError)) throw error;
    return undefined;
  }
}

/** The message of an error response. A proxy in front of the server may not answer in JSON. */
export async function whyNot(response: Response): Promise<string> {
  let message: string | undefined;
  try {
    ({ message } = (await response.json()) as { message?: string });
  } catch (error) {
    if (!(error instanceof SyntaxError)) throw error;
  }
  return message ?? (response.statusText || `the server answered ${String(response.status)}`);
}
