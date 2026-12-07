// AudioWorklet processor used in full processing mode.
// Mono input -> stereo output with one-pole low-pass, gain and
// equal-power pan, all driven by smoothed AudioParams.
class ParamProcessor extends AudioWorkletProcessor {
  static get parameterDescriptors() {
    return [
      { name: 'gain', defaultValue: 0.8, minValue: 0, maxValue: 1, automationRate: 'a-rate' },
      { name: 'pan', defaultValue: 0, minValue: -1, maxValue: 1, automationRate: 'a-rate' },
      { name: 'cutoff', defaultValue: 8000, minValue: 100, maxValue: 16000, automationRate: 'a-rate' },
    ];
  }

  constructor() {
    super();
    this.lowpassState = 0;
    this.lastCutoff = -1;
    this.coefficient = 1;
  }

  process(inputs, outputs, parameters) {
    const input = inputs[0];
    const output = outputs[0];
    if (!input || input.length === 0 || output.length < 2) {
      return true;
    }

    const mono = input[0];
    const outLeft = output[0];
    const outRight = output[1];
    const frameCount = outLeft.length;
    const gainParam = parameters.gain;
    const panParam = parameters.pan;
    const cutoffParam = parameters.cutoff;

    for (let i = 0; i < frameCount; i++) {
      const cutoff = cutoffParam.length > 1 ? cutoffParam[i] : cutoffParam[0];
      if (cutoff !== this.lastCutoff) {
        this.coefficient = 1 - Math.exp((-2 * Math.PI * cutoff) / sampleRate);
        this.lastCutoff = cutoff;
      }

      const gain = gainParam.length > 1 ? gainParam[i] : gainParam[0];
      const pan = panParam.length > 1 ? panParam[i] : panParam[0];

      const amplified = mono[i] * gain;
      this.lowpassState += this.coefficient * (amplified - this.lowpassState);

      const angle = (pan * 0.5 + 0.5) * (Math.PI / 2);
      outLeft[i] = this.lowpassState * Math.cos(angle);
      outRight[i] = this.lowpassState * Math.sin(angle);
    }
    return true;
  }
}

registerProcessor('param-processor', ParamProcessor);
