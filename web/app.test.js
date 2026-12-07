import test from 'node:test';
import assert from 'node:assert/strict';

import { PhoneWidget } from './app.js';
import { RemoteFormatter } from './formatter-client.js';

globalThis.document = {
  createElement(tag) {
    return { tag, type: '', textContent: '', listeners: new Map(), append() {},
      addEventListener(type, fn) { this.listeners.set(type, fn); } };
  },
};

// Minimal DOM stub: enough event/listener surface for the widget without
// pulling in a browser environment.
class FakeElement {
  constructor() {
    this.value = '';
    this.hidden = false;
    this.textContent = '';
    this.innerHTML = '';
    this.selectionStart = 0;
    this.selectionEnd = 0;
    this.listeners = new Map();
    this.children = new Map();
  }
  addEventListener(type, fn) {
    this.listeners.set(type, fn);
  }
  removeEventListener(type) {
    this.listeners.delete(type);
  }
  dispatch(type, event = {}) {
    this.listeners.get(type)?.(event);
  }
  setSelectionRange(start, end) {
    this.selectionStart = start;
    this.selectionEnd = end;
  }
  querySelector(selector) {
    if (!this.children.has(selector)) this.children.set(selector, new FakeElement());
    return this.children.get(selector);
  }
  append() {}
  appendChild() {}
}

function makeWidget(region = 'US') {
  const elements = {
    input: new FakeElement(),
    regionSelect: new FakeElement(),
    confirmBar: new FakeElement(),
    statusEl: new FakeElement(),
    jobsEl: new FakeElement(),
  };
  elements.regionSelect.value = region;
  const formatter = new RemoteFormatter('http://127.0.0.1:1');
  const widget = new PhoneWidget({ ...elements, formatter });
  return { ...elements, widget, formatter };
}

test('typing reformats and maps the caret consistently', () => {
  const { input } = makeWidget();
  input.value = '212';
  input.selectionStart = input.selectionEnd = 3;
  input.dispatch('input');
  assert.equal(input.value, '+1 212');
  assert.equal(input.selectionStart, 6);
});

test('backspace across a separator deletes the preceding digit', () => {
  const { input } = makeWidget();
  input.value = '+1 212 5';
  input.selectionStart = input.selectionEnd = 8; // after the space
  input.dispatch('keydown', { key: 'Backspace', preventDefault() {} });
  assert.equal(input.value, '+1 212');
});

test('backspace inside the fixed prefix deletes the first national digit', () => {
  const { input } = makeWidget();
  input.value = '+1 212';
  input.selectionStart = input.selectionEnd = 1;
  input.dispatch('keydown', { key: 'Backspace', preventDefault() {} });
  assert.equal(input.value, '+1 2');
});

test('region switch asks for confirmation and never drops digits silently', () => {
  const { input, regionSelect, confirmBar, widget } = makeWidget();
  input.value = '+1 212 555 0199';
  input.selectionStart = input.selectionEnd = input.value.length;

  regionSelect.value = 'CN';
  regionSelect.dispatch('change');
  // Select is reverted and the confirmation bar appears.
  assert.equal(regionSelect.value, 'US');
  assert.equal(confirmBar.hidden, false);
  assert.ok(widget.pendingConfirm);

  // Rejecting keeps the old region.
  confirmBar.querySelector('[data-confirm-no]').listeners.get('click')();
  assert.equal(regionSelect.value, 'US');
  assert.equal(confirmBar.hidden, true);

  regionSelect.value = 'CN';
  regionSelect.dispatch('change');
  confirmBar.querySelector('[data-confirm-yes]').listeners.get('click')();
  // Convertible digits survive under the new rule.
  assert.equal(regionSelect.value, 'CN');
  assert.equal(input.value, '+86 212 5550 199');
});

test('unknown region falls back conservatively without prefixes', () => {
  const { input } = makeWidget('ZZ');
  input.value = '+99 123 456';
  input.selectionStart = input.selectionEnd = 11;
  input.dispatch('input');
  assert.equal(input.value, '99123456');
  assert.equal(input.selectionStart, 8);
});
