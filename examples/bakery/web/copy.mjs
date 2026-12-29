// Puts the pages that need no build next to the built ones, in dist.
import { cpSync } from 'node:fs';

cpSync('react/index.html', 'dist/react/index.html');
cpSync('html', 'dist/html', { recursive: true });
cpSync('tokens.css', 'dist/html/tokens.css');
