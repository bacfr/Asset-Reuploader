const byId = (id) => document.getElementById(id);
const format = new Intl.NumberFormat();
const states = { idle: "Idle", uploading: "Uploading", delivering: "Sending results", finished: "Finished", failed: "Failed" };

async function refresh() {
  try {
    const response = await fetch("/status", { cache: "no-store" });
    if (!response.ok) throw new Error("Could not read upload status");
    const run = await response.json();
    const processed = Math.min(run.total, Math.max(run.processed, run.uploaded));
    const percent = run.total > 0 ? Math.floor(processed * 100 / run.total) : 0;
    const seconds = Math.floor(run.elapsedMs / 1000);
    byId("state").textContent = states[run.state] || "Unknown";
    byId("asset").textContent = run.assetType ? `${run.assetType} upload` : "Current upload";
    byId("progress").value = percent / 100;
    byId("stage").textContent = run.state === "uploading" ? "Processing asset IDs" : run.state === "idle" ? "Waiting for a request" : states[run.state] || "";
    byId("percent").textContent = `${percent}%`;
    byId("processed").textContent = `${format.format(processed)} / ${format.format(run.total)}`;
    byId("uploaded").textContent = format.format(run.uploaded);
    byId("elapsed").textContent = seconds >= 60 ? `${Math.floor(seconds / 60)}m ${seconds % 60}s` : `${seconds}s`;
    const lines = run.events?.length ? run.events : ["Upload activity will appear here."];
    byId("events").replaceChildren(...lines.map((line) => {
      const item = document.createElement("li");
      item.textContent = line;
      return item;
    }));
  } catch {
    byId("state").textContent = "Disconnected";
  } finally {
    setTimeout(refresh, 1000);
  }
}
refresh();
