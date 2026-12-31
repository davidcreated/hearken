# hearken

Offline voice control for the home, in Go.

hearken turns what someone says into something a home can do: *"turn off the
living room heater"*, *"set the kitchen to Away mode"*, *"turn off
everything"*. It hears the words on the device with
[TinyASR](https://github.com/dkaraush/tinyasr), matches the spoken name to
your devices, rooms and modes, and asks which one when a name is ambiguous.

It is built in stages:

1. **Commands (done):** a parser for the many ways people phrase a command,
   a name matcher, modes chosen by place, and user shortcuts and nicknames.
   Pure Go, no dependencies.
2. **Speech recognition (done):** TinyASR run from Go through cgo, with
   pinned models and end-of-turn detection.
3. **Training:** improving recognition of home-command speech.
4. **Mobile:** builds of the library that iOS and Android apps can call.

Next up is a keyword spotter for the wake phrase. See
[docs/ROADMAP.md](docs/ROADMAP.md).

## Use it

```sh
go get github.com/davidcreated/hearken
```

```go
parser, err := hearken.NewParser(`^hey (home )?flex `) // your wake phrase, or ""
if err != nil {
	return err
}
heard := "Hey Flex, could you set the kitchen to Away mode for me"
command, ok := parser.Parse(heard)
if !ok {
	if parser.AsksToAdjust(heard) {
		// "dim the lights", "set the AC to 22": say you can only switch things
	}
	return errors.New("not a command")
}
// command: {Action: "on", Kind: "mode", Target: "away",
//           Place: {Kind: "space", Name: "kitchen"}}

switch t := hearken.Resolve(command, home).(type) {
case hearken.ModeTarget:
	// turn t.Mode on
case hearken.Ambiguous:
	// ask which of t.Options was meant
case hearken.NoMatch:
	// say nothing has that name
}
```

`home` lists your devices, rooms and modes (`hearken.Home`). Users can add
their own phrases with `Parser.FindShortcut` and other names for things with
`FindNickname`.

The parser reads polite wrappers ("could you please ... for me"), status
questions ("did I leave the heater on?"), bare commands ("lights off") and
names that the recogniser split or joined ("a way mode" for Away, "aircon"
for Air Con).

### Choosing between modes with the same name

Homes often have a Home mode in general and one in each room.
`ChooseMode` settles which one was meant without asking where it can. It
looks at a place said in the name ("kitchen Home mode"), at whether the
mode is already on ("turn off Home mode" only means the ones that are on),
and at what the person picked last time:

```go
switch c := hearken.ChooseMode(command.Target, command.Place, command.Action, home.Modes, remembered).(type) {
case hearken.ModeChosen:
	// switch c.Mode
case hearken.ModeQuestion:
	// ask "which one?", listing c.Options (General first, then rooms by name)
	// and read the answer with hearken.ParseModeAnswer
case hearken.ModeAlreadySet:
	// say it is already on (or off)
}
```

`Picks` remembers the last mode chosen for each spoken name, newest first,
and serialises to JSON so you can store it wherever you like.

### Requests for things

Package `request` reads spoken requests for things in a shared space such
as an office, a rental or a venue: *"I need two towels and a pillow"*,
*"can I get some water"*. `Parse` returns what was asked for and how many.
`Match` sends each thing to the department whose catalogue lists it and
says whether the order can go, nothing offers it, or the department is
closed. `ParseConfirm` reads the answer to "shall I send it?", and "no"
always wins.

### The listening session

Package `session` holds the timing rules around the microphone as a state
machine whose effects are data:

- the chime plays once the microphone is really open, once per question;
- a wake phrase gets 700 ms for a command in the same breath before the
  greeting;
- silence restarts in 300 ms, and errors back off 1, 2, 4, then 8 s;
- an unavailable recogniser falls back to the other route once.

You feed it what happened and carry out what it returns:

```go
m := session.New(session.Config{Greeting: "What would you like?", CannotListen: "I can't listen right now."})
for _, effect := range m.Step(session.Start{}) {
	switch e := effect.(type) {
	case session.Speak:
		// say e.Text, then m.Step(session.SpeechFinished{})
	case session.StartRecognizer:
		// start listening on e.Route
	case session.PlayChime:
		// play the "speak now" tone
	case session.After:
		// after e.Delay, m.Step(session.TimerFired{Timer: e.Timer})
	case session.Handle:
		// carry out e.Text, then m.Step(session.Reply{Message: ...})
	}
}
```

There are no goroutines or clocks inside, so the whole session can be
tested with a table.

### Speech recognition

The `tinyasr` package runs TinyASR, an Apache-2.0 recogniser of about
40 MB that runs on the device and tells you when the speaker has finished
a sentence. Event parsing, the transcript, model pins, downloads and WAV
reading are plain Go. The cgo bindings are behind the `tinyasr` build tag,
so the rest of hearken builds without a C toolchain.

```sh
scripts/build-tinyasr.sh           # needs git and Rust 1.85+
go run ./cmd/hearken models fetch  # the pinned models, checked by SHA-256
export CGO_LDFLAGS="-L$PWD/.tinyasr/lib -Wl,-rpath,$PWD/.tinyasr/lib"
go build -tags tinyasr ./cmd/hearken
./hearken transcribe --home examples/home.json command.wav
```

```go
models, err := tinyasr.LoadDir(".tinyasr/models")
if err != nil {
	return err
}
defer models.Close()
heard, err := models.Transcribe(pcm, tinyasr.Language, tinyasr.Context{Names: deviceNames})
```

For live audio, open a `Session`, `Push` 16 kHz samples as they arrive,
and add the events to a `Transcript`. It ends the turn when the
end-of-turn model is sure, or 2.5 s after an unsure pause.

### From a terminal

```sh
go install github.com/davidcreated/hearken/cmd/hearken@latest
hearken parse "turn off the living room heater"
hearken match --home examples/home.json "set the kitchen to away mode"
```

## The spec

[`spec/`](spec) holds every case the library is tested against, as plain
JSON: phrasings, matches, mode choices, requests, whole listening sessions
and TinyASR transcripts. It is language-neutral, so a port to another
language can run the same cases and stay in step.

## Licence

Copyright 2026 David Roberts. Licensed under the
[Apache License 2.0](LICENSE). TinyASR is Apache-2.0 too; its models are
published by TelegramMessenger on
[Hugging Face](https://huggingface.co/TelegramMessenger/TinyASR) under
their own terms. See [tinyasr/include/NOTICE](tinyasr/include/NOTICE).
