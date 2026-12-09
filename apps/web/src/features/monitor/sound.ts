// Beeps made with Web Audio: nothing to download. Each kind has its own pitch and count.
const PATTERNS = {
  "order.created": [880],
  "session.warning": [660, 660],
  "session.expired": [440, 440, 440],
  "staff.call": [1175, 988, 1175],
};

export type Kind = keyof typeof PATTERNS;

export function play(audio: AudioContext, kinds: Kind[]) {
  let at = audio.currentTime;
  for (const kind of new Set(kinds)) {
    for (const hz of PATTERNS[kind]) {
      const osc = audio.createOscillator();
      osc.frequency.value = hz;
      osc.connect(audio.destination);
      osc.start(at);
      osc.stop(at + 0.2);
      at += 0.3;
    }
    at += 0.3;
  }
}
