// Original scores for this game. Each bar contains the bass, four chord
// tones and an answering phrase. The two arrangements use different rhythms.
const terrace = [
  [43,[59,62,66,69],[74,71,69,66]],
  [45,[59,61,64,66],[64,69,71]],
  [42,[57,61,64,69],[73,76,73,69]],
  [47,[57,61,62,66],[66,62]],
  [40,[55,59,62,66],[67,71,74,78]],
  [43,[58,62,64,69],[76,74,70]],
  [38,[54,57,61,64],[69,66,64,61]],
  [45,[55,59,62,64],[64,67,69]],
  [43,[59,62,66,69],[74,71,69,78]],
  [45,[59,61,64,66],[76,73,71]],
  [42,[57,61,64,69],[73,69,64,61]],
  [47,[57,60,63,66],[63,66,69]],
  [40,[55,59,62,66],[71,67,64,62]],
  [45,[55,59,61,64],[61,64,71,69]],
  [38,[54,57,61,64],[66,64,62]],
  [38,[55,57,60,64],[64,69,72]]
];
const orbit = [
  [36,[55,58,62,63],[75,79,82,77]],
  [43,[53,58,62,65],[74,70,67]],
  [41,[57,60,63,67],[69,75,72,67]],
  [46,[56,60,62,65],[65,68]],
  [39,[55,58,62,65],[67,74,77,79]],
  [38,[53,57,60,65],[81,77,72]],
  [41,[53,58,62,67],[74,70,67,65]],
  [43,[53,59,62,68],[68,71,74]],
  [36,[55,58,62,63],[75,79,82,86]],
  [43,[53,58,62,65],[82,79,77]],
  [41,[57,60,63,67],[75,77,72,69]],
  [46,[56,60,62,65],[70,65]],
  [44,[55,60,63,67],[72,79,75,70]],
  [39,[55,58,62,65],[67,70,74]],
  [38,[56,60,62,65],[77,74,72,68]],
  [43,[53,59,62,65],[67,71,74]]
];

// Render once off the live audio clock. A loop needs only a single playing
// source, even on a large board or when a slow frame delays a game update.
export async function compose(track) {
  const night = track === "orbit", bars = night ? orbit : terrace;
  const beat = 60 / (night ? 112 : 88), rate = 24000;
  const length = Math.round(bars.length * 4 * beat * rate);
  const tail = rate * 2;
  const ctx = new OfflineAudioContext(2,length + tail,rate);
  const piano = ctx.createPeriodicWave(new Float32Array(5),Float32Array.of(0,1,.24,.1,.04));
  const flute = ctx.createPeriodicWave(new Float32Array(5),Float32Array.of(0,1,.06,.16,.03));

  function channel(pan) {
    const stereo = ctx.createStereoPanner();
    stereo.pan.value = pan;
    stereo.connect(ctx.destination);
    return stereo;
  }
  const lead = channel(.14), keys = channel(-.26), bass = channel(0), sparkle = channel(.42);
  const echo = ctx.createDelay(1), echoLevel = ctx.createGain();
  echo.delayTime.value = beat * .75;
  echoLevel.gain.value = .16;
  lead.connect(echo).connect(echoLevel).connect(keys);

  function note(out, at, pitch, beats, level, wave = "sine") {
    const time = at * beat, end = time + beats * beat;
    const osc = ctx.createOscillator(), env = ctx.createGain();
    if (typeof wave === "string") osc.type = wave;
    else osc.setPeriodicWave(wave);
    osc.frequency.value = 440 * 2 ** ((pitch - 69) / 12);
    env.gain.setValueAtTime(0,time);
    env.gain.linearRampToValueAtTime(level,time + (out === keys ? .022 : .008));
    env.gain.exponentialRampToValueAtTime(level * .26,time + (end-time) * .58);
    env.gain.exponentialRampToValueAtTime(.00001,end);
    osc.connect(env).connect(out);
    osc.start(time);
    osc.stop(end);
  }
  // A soft drum pulse and a short brushed offbeat distinguish play from
  // the quieter lobby. Both transients are synthesized here, once per loop.
  function drum(brush) {
    const buffer = ctx.createBuffer(1,rate * (brush ? .08 : .25),rate);
    const data = buffer.getChannelData(0);
    let previous = 0;
    for (let i = 0; i < data.length; i++) {
      const t = i / rate, noise = brush ? Math.random() - .5 : 0;
      data[i] = brush ? (noise-previous) * .056 * Math.exp(-75*t) :
        Math.sin(2*Math.PI*(54*t + 1.1*(1-Math.exp(-75*t)))) * .125 * Math.exp(-22*t);
      previous = noise;
    }
    return at => {
      const hit = ctx.createBufferSource();
      hit.buffer = buffer;
      hit.connect(brush ? sparkle : bass);
      hit.start(at * beat);
    };
  }
  const kick = night && drum(false), brush = night && drum(true);
  bars.forEach(([root,chord,phrase],i) => {
    const start = i * 4;
    const rhythm = night ? [0,.75,1.5,2.75] : [0,.6,1.6,2.5];
    phrase.forEach((pitch,n) => {
      const time = start + rhythm[n] + (i % 2 ? .5 : 0);
      note(lead,time,pitch,n === phrase.length-1 ? 1.55 : .96,n ? .113 : .137,night ? flute : piano);
      if (!night) note(sparkle,time,pitch+12,.32,.024);
    });
    note(bass,start,root,1.8,.146,"triangle");
    note(bass,start+2,root+(i%2 ? 7 : 0),1.25,.115,"triangle");
    if (night || i%4 === 3) note(bass,start+3.5,root+12,.44,.074);
    for (const pitch of chord) {
      note(keys,start+(night ? .5 : 0),pitch,1.65,.047,piano);
      note(keys,start+(night ? 2.5 : 2.6),pitch,.95,.036,piano);
    }
    if (night) {
      kick(start);
      kick(start + (i%4 === 3 ? 1.75 : 2));
      brush(start+1);
      brush(start+3);
      if (i%4 === 3) brush(start+3.5);
      for (const [j,n] of [0,2,1,3].entries()) {
        note(sparkle,start+j+.5,chord[n]+12,.55,.044,"triangle");
      }
    } else {
      note(sparkle,start+3.6,chord[i%4]+12,.4,.036);
    }
  });
  // Fold releases and the single echo over the seam. No silence or new
  // attack is inserted when the browser wraps from the last bar to bar one.
  const rendered = await ctx.startRendering();
  const loop = ctx.createBuffer(2,length,rate);
  for (let c = 0; c < 2; c++) {
    const samples = rendered.getChannelData(c), output = loop.getChannelData(c);
    output.set(samples.subarray(0,length));
    for (let i = 0; i < tail; i++) output[i] += samples[length+i];
  }
  return loop;
}
