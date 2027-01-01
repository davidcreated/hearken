# Roadmap

## 1. Commands (done)

Parse what was said into an action and a target, match the target to a
home's devices, rooms and modes, and support user shortcuts and nicknames.
Pure Go with no dependencies, tested against the JSON cases in `spec/`.

Since the first version, the parser reads many more phrasings, and modes
can be chosen by place, by whether they are on and by the last pick. Two
packages sit alongside it: `request` for spoken requests for things, and
`session` for the listening session's timing rules.

## 2. Speech recognition in Go (done)

Turn microphone audio into text on the device, with no cloud.

- The `tinyasr` package runs [TinyASR](https://github.com/dkaraush/tinyasr)
  (Apache-2.0) through cgo, behind the `tinyasr` build tag. TinyASR was
  picked over sherpa-onnx because it is small (about 40 MB with its voice
  activity detector), streams, and says when the speaker has finished a
  sentence, which is what a short spoken command needs.
- Models are pinned by Hugging Face revision and SHA-256, and
  `hearken models fetch` downloads and checks them.
- CI builds the library from a pinned commit and runs the tagged tests
  against the real models.

Next in this stage: a keyword spotter for the wake phrase, so a device can
listen for "hey flex" without running the full recogniser. Then measure
recognition on the phrases in `spec/`, so later training has a baseline to
beat.

## 3. Training

Improve recognition of home-command speech.

- Training runs in Python (the model toolkits are Python), in a
  `training/` folder with its own instructions; Go only runs the result.
- Data follows [DATA.md](DATA.md). Speakers are split between training and
  testing so results reflect voices the model has not heard.
- Each trained model is published with its word error rate on the test
  set next to the baseline's.

## 4. Mobile

Builds of the library that iOS and Android apps call directly.

- Apps can already call TinyASR's C library directly, port the `session`
  rules and check themselves against the spec cases.
- Still planned: a small C interface over the Go API, built as a shared
  library for Android (per CPU architecture) and a static library for iOS,
  with an example of calling it from a Flutter app through Dart FFI.
