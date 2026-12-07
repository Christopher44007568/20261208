"use strict";

async function boot() {
  const input = $("file-input");
  $("pick-btn").addEventListener("click", () => input.click());
  input.addEventListener("change", () => {
    const file = input.files && input.files[0];
    if (file) uploadFile(file);
    input.value = "";
  });

  initCanvasInteractions();

  try {
    await refreshRecords();
  } catch (err) {
    showToast(describeFault(err), true);
  }
  renderAll();
}

document.addEventListener("DOMContentLoaded", boot);
