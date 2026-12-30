// Keep each cue short and independent. A flood plays once per action,
// regardless of how many tiles were uncovered.
const pitches = {
  reveal: [740], flood: [740, 988, 1175],
  flag: [880, 740], question: [587, 880], clear: [493],
  countdown: [1047], start: [440, 660, 880], win: [523, 659, 784, 1047],
  loss: [330, 262, 196], reward: [784, 1175, 1568]
};

// Start and end frequencies in Hz, then duration in seconds. A single
// quiet glide leaves room for game cues even during rapid menu changes.
const controls = {
  click:   [640,  480, .075],
  open:    [490,  790, .115],
  close:   [560,  320, .105],
  select:  [810,  960, .075],
  confirm: [650, 1080, .135]
};

export function playEffect(context, output, style, kind) {
  const now = context.currentTime;
  const arcade = style === "arcade", bubble = style === "bubble";
  const attack = bubble ? .006 : arcade ? .002 : 0;

  function tone(wave, from, to, peak, duration, delay = 0, glide = duration) {
    const osc = context.createOscillator(), gain = context.createGain();
    const start = now + delay, end = start + duration;
    osc.type = wave;
    osc.frequency.setValueAtTime(from, start);
    if (from !== to) osc.frequency.exponentialRampToValueAtTime(to, start + glide);
    gain.gain.setValueAtTime(attack ? 0 : peak, start);
    if (attack) gain.gain.linearRampToValueAtTime(peak, start + attack);
    gain.gain.exponentialRampToValueAtTime(.0001, end);
    osc.connect(gain).connect(output);
    osc.start(start);
    osc.stop(kind === "mine" ? end : end + .01);
  }

  if (Object.hasOwn(controls, kind)) {
    const [from,to,duration] = controls[kind];
    if (bubble) tone("sine", from * .55, to * .86, .052, duration * 1.3, 0, .038);
    else if (arcade) tone("square", from, to, .018, duration, 0, .012);
    else tone("triangle", from, to, .055, duration, 0, .026);
    return;
  }

  if (kind === "mine") {
    if (bubble) {
      tone("sine", 230, 65, .125, .34);
      tone("sine", 420, 155, .052, .26, .06);
    } else if (arcade) {
      tone("triangle", 270, 50, .145, .31);
      tone("square", 480, 94, .026, .18, .025);
    } else {
      tone("sine", 190, 42, .19, .32);
      tone("sine", 930, 830, .045, .72);
    }
    return;
  }

  if (!Object.hasOwn(pitches, kind)) return;
  const chime = kind === "countdown";
  const spacing = kind === "flood" ? .042 : arcade ? .066 : .088;
  pitches[kind].forEach((hz, i) => {
    const delay = i * spacing;
    if (bubble) {
      // A soft rise into each note gives even a single tap a rounded pop.
      tone("sine", hz * .58, hz * .86, .066, chime ? .44 : .21, delay, .038);
    } else if (arcade) {
      // Add a quiet square-wave octave while keeping one oscillator per countdown tick.
      tone("triangle", hz, hz * 1.125, .079, chime ? .34 : .13, delay, .012);
      if (!chime) tone("square", hz * 2.25, hz * 2.25, .012, .072, delay);
    } else {
      tone(chime ? "sine" : "triangle", hz, hz, .09, chime ? .42 : .14, delay);
    }
  });
}
