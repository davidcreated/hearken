package tinyasr

// ModelFile is one pinned model file: published gzipped on Hugging Face
// with GzipSHA256, unpacked to Size bytes with SHA256.
type ModelFile struct {
	Name       string
	GzipSHA256 string
	SHA256     string
	Size       int64
}

// Revision is the Hugging Face revision of TelegramMessenger/TinyASR the
// pins below come from.
const Revision = "0b8ad96c026b90e3d47e20fa2b3d7b0c87a68239"

// ModelsURL is where the pinned files are downloaded from; each file is
// ModelsURL + "/" + Name + ".gz".
const ModelsURL = "https://huggingface.co/TelegramMessenger/TinyASR/resolve/" + Revision + "/models"

// Language is the language the pinned recogniser is used for. It also
// knows Russian and Ukrainian.
const Language = "en"

// Recognizer is the English, Russian and Ukrainian recogniser.
var Recognizer = ModelFile{
	Name:       "en-ru-uk.tzf",
	GzipSHA256: "5215d4e6c90b9c119f1267862d83833ba5b6ea9c28c5df4ebefe4265e26f2f53",
	SHA256:     "78ab8bfdf294829dcc804ec9403283bb9ce4e69483ea59812c49ea5934b7ee69",
	Size:       38257705,
}

// VAD is the Silero voice activity detector TinyASR uses to find pauses.
var VAD = ModelFile{
	Name:       "silero_vad.onnx",
	GzipSHA256: "4f4fd094f7d05a852d037c5c190c91fd2c0b87047f4f788da63ad7322e7fbc13",
	SHA256:     "f6f4407b41e05e277e7f5cfd9b9ae957b1dfe763c6076a934734c0b448e09b31",
	Size:       2204103,
}

// ModelFiles is every file Load needs.
var ModelFiles = []ModelFile{Recognizer, VAD}
