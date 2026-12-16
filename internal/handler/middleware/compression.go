package middleware

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/http/headers"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/interfaces"
	"go.uber.org/zap"
)

const gzipWritersPoolSize = 4

// Compression распаковывает gzip-запросы и сжимает HTML- и JSON-ответы для клиентов с поддержкой gzip.
type Compression struct {
	logger      interfaces.Logger
	gzipWriters chan *gzip.Writer
}

// NewCompression создаёт gzip-middleware с небольшим пулом переиспользуемых writer.
func NewCompression(logger interfaces.Logger) *Compression {
	return &Compression{
		logger:      logger,
		gzipWriters: make(chan *gzip.Writer, gzipWritersPoolSize),
	}
}

// Do добавляет обработку gzip перед вызовом следующего хендлера.
func (c *Compression) Do(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		oldResponseWriter := resp

		if c.isAcceptEncoding(req) {
			gzipWriter := c.getGzipWriter(resp)

			defer func() {
				_ = gzipWriter.Close()
				c.putGzipWriter(gzipWriter)
			}()

			oldResponseWriter = newCompressWriter(resp, gzipWriter)
		}

		if c.isContentEncoded(req) {
			cr, err := newCompressReader(req.Body)
			if err != nil {
				c.logger.Warn("Create compression reader", zap.Error(err))
				http.Error(resp, "Create compression error", http.StatusInternalServerError)
				return
			}
			defer func() { _ = cr.Close() }()
			req.Body = cr
		}

		handler.ServeHTTP(
			newResponseSupportedTypeWriter(
				oldResponseWriter,
				resp,
				headers.ValueTextHTML,
				headers.ValueApplicationJSON,
			),
			req,
		)
	})
}

func (c *Compression) getGzipWriter(destination io.Writer) *gzip.Writer {
	select {
	case writer := <-c.gzipWriters:
		writer.Reset(destination)
		return writer
	default:
		writer, _ := gzip.NewWriterLevel(destination, gzip.BestSpeed)
		return writer
	}
}

func (c *Compression) putGzipWriter(writer *gzip.Writer) {
	writer.Reset(io.Discard)

	select {
	case c.gzipWriters <- writer:
	default:
	}
}

func (c *Compression) isAcceptEncoding(req *http.Request) bool {
	return strings.Contains(req.Header.Get(headers.KeyAcceptEncoding), headers.ValueGzip)
}

func (c *Compression) isContentEncoded(req *http.Request) bool {
	return strings.Contains(req.Header.Get(headers.KeyContentEncoding), headers.ValueGzip)
}

type compressWriter struct {
	http.ResponseWriter
	writer io.Writer
}

func newCompressWriter(responseWriter http.ResponseWriter, writer io.Writer) *compressWriter {
	return &compressWriter{
		ResponseWriter: responseWriter,
		writer:         writer,
	}
}

func (w *compressWriter) Write(b []byte) (int, error) {
	return w.writer.Write(b)
}

type compressReader struct {
	reader     io.ReadCloser
	gzipReader *gzip.Reader
}

func newCompressReader(reader io.ReadCloser) (*compressReader, error) {
	gzipReader, err := gzip.NewReader(reader)
	if err != nil {
		return nil, err
	}

	return &compressReader{reader: reader, gzipReader: gzipReader}, nil
}

func (r compressReader) Read(p []byte) (n int, err error) {
	return r.gzipReader.Read(p)
}

func (r *compressReader) Close() error {
	if err := r.reader.Close(); err != nil {
		return err
	}

	return r.gzipReader.Close()
}

type responseSupportedTypeWriter struct {
	http.ResponseWriter
	rawWriter http.ResponseWriter

	compressedContentTypes []string
}

func newResponseSupportedTypeWriter(
	responseWriter http.ResponseWriter,
	rawWriter http.ResponseWriter,
	compressedContentTypes ...string,
) *responseSupportedTypeWriter {
	return &responseSupportedTypeWriter{
		ResponseWriter:         responseWriter,
		rawWriter:              rawWriter,
		compressedContentTypes: compressedContentTypes,
	}
}

func (w *responseSupportedTypeWriter) Write(b []byte) (int, error) {
	if w.isSupportedContentType() {
		w.rawWriter.Header().Set(headers.KeyContentEncoding, headers.ValueGzip)
		return w.ResponseWriter.Write(b)
	}

	return w.rawWriter.Write(b)
}

func (w *responseSupportedTypeWriter) WriteHeader(statusCode int) {
	if w.isSupportedContentType() {
		w.rawWriter.Header().Set(headers.KeyContentEncoding, headers.ValueGzip)
	}

	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *responseSupportedTypeWriter) isSupportedContentType() bool {
	contentType := w.Header().Get(headers.KeyContentType)
	for _, supportedType := range w.compressedContentTypes {
		if strings.Contains(contentType, supportedType) {
			return true
		}
	}

	return false
}
