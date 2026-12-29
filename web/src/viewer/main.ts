import { Feed } from './feed.ts';
import { bindKeys } from './keys.ts';
import { Viewer } from './viewer.ts';

const viewer = new Viewer();
bindKeys(viewer);
new Feed({
  canvas: (canvas) => {
    viewer.setCanvas(canvas);
  },
  frames: (changes) => {
    viewer.applyFrames(changes);
  },
  show: (target) => {
    viewer.show(target);
  },
  notes: () => {
    viewer.refetchNotes();
  },
  offline: (offline) => {
    viewer.setOffline(offline);
  },
});
