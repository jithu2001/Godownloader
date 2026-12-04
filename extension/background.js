// Records the video streams each tab loads (like Video Downloader Plus) so sites yt-dlp doesn't know still work.
// Stored in storage.session because the service worker is stopped when idle.
const mediaType = /mpegurl|dash\+xml|^video\/(?!mp2t)|^audio\//i; // skip .ts segments
const mediaExt = /\.(m3u8|mpd|mp4|webm|mov|mkv)(\?|$)/i;
const notMedia = /javascript|html|json|css|image\//i; // e.g. Dailymotion's player script at a .m3u8 address
const isManifest = u => /\.(m3u8|mpd)(\?|$)/i.test(u) || /mpegurl|dash/i.test(u);

chrome.webRequest.onResponseStarted.addListener(async ({ tabId, url, responseHeaders = [] }) => {
  if (tabId < 0 || /\.m4s(\?|$)/i.test(url) || /^http:\/\/(127\.0\.0\.1|localhost):47823\//.test(url)) return; // m4s = DASH segment; skip our own server
  const type = responseHeaders.find(h => h.name.toLowerCase() === "content-type")?.value ?? "";
  if (!mediaType.test(type) && !(mediaExt.test(url) && !notMedia.test(type))) return;
  const key = "t" + tabId;
  const list = (await chrome.storage.session.get(key))[key] ?? [];
  if (list.some(m => m.url === url)) return;
  list.push({ url, manifest: isManifest(url) || /mpegurl|dash/i.test(type) });
  await chrome.storage.session.set({ [key]: list });
  chrome.action.setBadgeText({ tabId, text: String(list.length) });
}, { urls: ["<all_urls>"] }, ["responseHeaders"]);

// New page in the tab: forget the old page's media.
chrome.tabs.onUpdated.addListener((tabId, { url }) => { if (url) chrome.storage.session.remove("t" + tabId); });
chrome.tabs.onRemoved.addListener(tabId => chrome.storage.session.remove("t" + tabId));

chrome.action.onClicked.addListener(async tab => {
  if (!tab.url?.startsWith("http")) return;
  const list = (await chrome.storage.session.get("t" + tab.id))["t" + tab.id] ?? [];
  // shortcut: picks one stream (first HLS/DASH manifest, else first file); add a chooser if pages with several videos matter.
  const media = list.find(m => m.manifest) ?? list[0];
  const q = media ? { url: media.url, referer: tab.url } : { url: tab.url }; // nothing sniffed: let yt-dlp read the page
  chrome.tabs.create({ url: "http://127.0.0.1:47823/?" + new URLSearchParams(q) });
});
