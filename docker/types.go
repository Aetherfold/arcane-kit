package docker

type (
	// ProgressWriterKey is the context key for an io.Writer that receives
	// operation progress output, such as a writer wrapping an HTTP response.
	ProgressWriterKey struct{}
)
