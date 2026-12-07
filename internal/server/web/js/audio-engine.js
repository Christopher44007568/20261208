// AudioEngine owns the Web Audio graph and never exposes automation
// scheduling across source changes. Full mode uses an AudioWorklet;
// failure mode uses a conservative native-node bypass graph.
export class AudioEngine {
  constructor() {
    this.ctx = null;
    this.mode = 'uninitialized';
    this.failureReason = '';
    this.sourceNodes = new Map();
    this.activeSourceId = null;
    this.audioBuffers = new Map();
    this.params = { gain: 0.8, pan: 0, lowpass: 8000 };
    this.ramps = { gain: 0.12, pan: 0.16, lowpass: 0.22 };
    this.chain = null;
    this.playing = false;
  }

  async ensureContext() {
    if (!this.ctx) this.ctx = new AudioContext();
    if (this.ctx.state === 'suspended') await this.ctx.resume();
  }

  async loadBuffers(sources) {
    for (const source of sources) {
      const response = await fetch(source.url);
      const data = await response.arrayBuffer();
      this.audioBuffers.set(source.id, await this.ctx.decodeAudioData(data));
    }
  }

  // Builds the processing graph. Module load/construction failures drop
  // into the conservative bypass with the underlying reason attached.
  async configureProcessing(moduleInfo) {
    await this._disposeChain();
    if (moduleInfo.status === 'failed') {
      this._buildBypass(moduleInfo.reason || '处理模块加载失败');
      return;
    }
    try {
      await this.ctx.audioWorklet.addModule(moduleInfo.worklet);
      const node = new AudioWorkletNode(this.ctx, 'param-processor', {
        numberOfInputs: 1,
        numberOfOutputs: 1,
        outputChannelCount: [2],
      });
      node.connect(this.ctx.destination);
      this.chain = { kind: 'worklet', node, input: node };
      this.mode = 'full';
      this.failureReason = '';
      this._applyCurrentValues();
    } catch (cause) {
      this._buildBypass(`处理模块初始化失败：${cause.message}`);
    }
  }

  _buildBypass(reason) {
    const filter = this.ctx.createBiquadFilter();
    filter.type = 'lowpass';
    const gain = this.ctx.createGain();
    const panner = this.ctx.createStereoPanner();
    filter.connect(gain);
    gain.connect(panner);
    panner.connect(this.ctx.destination);

    this.chain = { kind: 'bypass', input: filter, filter, gain, panner };
    this.mode = 'bypass';
    this.failureReason = reason;
    this.params.gain = Math.min(this.params.gain, 0.7);
    this.params.lowpass = Math.min(this.params.lowpass, 8000);
    this.ramps = { gain: 0.2, pan: 0.25, lowpass: 0.3 };
    this._applyCurrentValues();
  }

  async play(sourceId) {
    await this.ensureContext();
    this._stopActiveSource();
    const node = this._createSourceNode(sourceId);
    node.connect(this.chain.input);
    node.start();
    this.sourceNodes.set(sourceId, node);
    this.activeSourceId = sourceId;
    this.playing = true;
  }

  pause() {
    if (this.ctx && this.ctx.state === 'running') this.ctx.suspend();
    this.playing = false;
  }

  async resume() {
    await this.ensureContext();
    // Re-anchor at current values; stale automation is never resumed.
    this._applyCurrentValues();
    this.playing = true;
  }

  // Stops the old source and cancels its automation so old parameter
  // automation is never carried into the new source.
  switchSource(sourceId) {
    this._stopActiveSource();
    this._cancelAutomation();
    this.activeSourceId = null;
    if (this.playing) return this.play(sourceId);
    return Promise.resolve();
  }

  get currentSourceId() {
    return this.activeSourceId;
  }

  getCurrentValues() {
    return { ...this.params };
  }

  setRamps(rampMs) {
    this.ramps = {
      gain: (rampMs.gain ?? 120) / 1000,
      pan: (rampMs.pan ?? 160) / 1000,
      lowpass: (rampMs.lowpass ?? 220) / 1000,
    };
  }

  // Latest-wins scheduling: cancel in-flight ramps at the current value
  // and start one time-constant ramp toward the newest target only.
  setTarget(name, value) {
    this.params[name] = value;
    if (!this.ctx || !this.chain) return;
    const now = this.ctx.currentTime;
    const tau = Math.max(this.ramps[name] ?? 0.15, 0.08);
    const param = this._resolveParam(name);
    this._rampParam(param, value, now, tau);
  }

  resetToDefaults(specs) {
    for (const [name, spec] of Object.entries(specs)) {
      this.params[name] = spec.default;
    }
    this._applyCurrentValues();
  }

  _resolveParam(name) {
    if (this.chain.kind === 'worklet') {
      return this.chain.node.parameters.get(name === 'lowpass' ? 'cutoff' : name);
    }
    if (name === 'lowpass') return this.chain.filter.frequency;
    if (name === 'pan') return this.chain.panner.pan;
    return this.chain.gain.gain;
  }

  _rampParam(audioParam, value, now, tau) {
    if (audioParam.cancelAndHoldAtTime) audioParam.cancelAndHoldAtTime(now);
    else audioParam.cancelScheduledValues(now);
    audioParam.setTargetAtTime(value, now, tau);
  }

  _applyCurrentValues() {
    if (!this.ctx || !this.chain) return;
    for (const name of Object.keys(this.params)) {
      const param = this._resolveParam(name);
      param.cancelScheduledValues(this.ctx.currentTime);
      param.value = this.params[name];
    }
  }

  _cancelAutomation() {
    if (!this.chain) return;
    const now = this.ctx.currentTime;
    for (const name of Object.keys(this.params)) {
      const param = this._resolveParam(name);
      param.cancelScheduledValues(now);
      param.cancelAndHoldAtTime?.(now);
    }
  }

  _createSourceNode(sourceId) {
    const node = this.ctx.createBufferSource();
    node.buffer = this.audioBuffers.get(sourceId);
    node.loop = true;
    node.onended = () => this.sourceNodes.delete(sourceId);
    return node;
  }

  _stopActiveSource() {
    for (const [, node] of this.sourceNodes) {
      try { node.stop(); } catch { /* already stopped */ }
      node.disconnect();
    }
    this.sourceNodes.clear();
  }

  async _disposeChain() {
    this._stopActiveSource();
    if (this.chain?.kind === 'worklet') this.chain.node.disconnect();
    if (this.chain?.kind === 'bypass') this.chain.panner.disconnect();
    this.chain = null;
  }
}
