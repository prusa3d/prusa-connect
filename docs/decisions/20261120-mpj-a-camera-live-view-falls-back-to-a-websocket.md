---
title: "ADR-20261120-mpj: A camera live view falls back to a websocket"
description: "An H.264 live view that cannot connect over WebRTC plays over a websocket on the page's own port, and WebRTC opens the camera only once the browser connects."
date: 2026-11-20
status: proposed
supersedes: []
amends: [ADR-20261106-ypn]
tags:
  - adr
  - cameras
---
# ADR-20261120-mpj: A camera live view falls back to a websocket

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md) | Amends [ADR-20261106-ypn](20261106-ypn-a-camera-is-one-generic-type-with-a-still-source-and-an.md)

ADR-20261106-ypn plays an H.264 camera over WebRTC. The video then goes over
UDP, straight between the browser and the server. A browser that cannot reach
the server on UDP sees no video. That happens behind a tunnel that carries no
UDP, and in a container with no published UDP port.

The page itself always reaches the server, on its HTTPS port. A websocket on
that port carries the same pictures. It costs some latency on a bad network,
because TCP resends what UDP would drop, so it is the fallback and not the
first try.

## rules

1. An H.264 live view tries WebRTC first. It falls back to the live socket,
   `GET /api/v1/cameras/{camera}/live`, when the connection is not up five
   seconds after the answer. It does the same when a connected view draws no
   picture for ten seconds, and when the connection fails later.
2. Once one view has missed the five seconds of rule 1, every later view in
   that browser tab goes to the live socket first, after a reload too. The
   server's candidates are the same for every camera, so the next view would
   fail the same way. No other failure is remembered. A browser without
   WebCodecs keeps to WebRTC.
3. The live socket carries one picture per binary message: a flag byte, 1 for
   a keyframe, then the access unit in Annex-B framing. The first message is a
   keyframe, and every keyframe carries the parameter sets.
4. The browser decodes the socket with WebCodecs. A browser without WebCodecs
   says the view did not start, as a WebRTC view that never connects does. On
   a page without HTTPS, where a browser offers no WebCodecs, the words name
   HTTPS. A picture that does not decode costs the pictures up to the next
   keyframe, not the view. The view ends when five decoders fail in a row with
   nothing drawn.
5. A viewer about a second behind skips to the next keyframe, on the server
   and in the browser.
6. The live socket opens the camera before the upgrade, so a camera that does
   not answer is a 502 there. It refuses an Origin that is neither the
   request's own host nor one of the allowed origins, and logs the refusal.
7. The WebRTC relay opens the camera only once the browser connects. A view
   that never connects holds none of the camera's stream slots, and a camera
   that does not answer is no refusal of the offer.

## enforcement

The `cameralive_test.go` tests hold rules 3, 5 and 6 on the server, and
`TestEveryKeyframeOnTheLiveSocketCarriesTheParameterSets` holds rule 3's
parameter sets. `TestAViewerThatNeverDialsNeverOpensTheCamera` holds rule 7.
The `WebrtcSession` tests hold rule 1's two deadlines, the `carriageFirst`
and `PrinterCamerasPanel` tests hold rule 2, the `LiveDecoder` and
`PrinterCamerasPanel` tests hold rule 4, and the `h264` tests hold the framing
the browser reads.

## rejected

| option | why not |
|---|---|
| the websocket as the only path | a picture stalls on a lossy network, where WebRTC skips |
| fragmented MP4 through Media Source Extensions | a container built per picture, and no MSE on an iPhone before iOS 17.1 |
| a streamed HTTP response | a buffering proxy holds it, and `fetch` gives no message boundaries |
| a TURN relay | one more server to run, and a tunnel still carries no UDP |
| opening the camera before the WebRTC answer | a failed attempt holds a stream slot, and its fallback waits behind it |
| remembering every WebRTC failure | one camera that is down would move every camera to the socket |
| one deadline from the answer to the first picture | a camera slow to open would read as a server that cannot be reached |
