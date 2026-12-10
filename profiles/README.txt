После оптимизации совокупные аллокации уменьшились на 14,5 ГБ, а для gzip compress midlware и batch processor видны отрицательные значения.
Общий inuse немного вырос, поэтому основной результат — меньше аллокаций и меньше памяти именно в изменённых функциях.

edvac@MacBook-Air-edvac metrics-server % go tool pprof -top -diff_base=profiles/base.pprof profiles/result.pprof
File: main
Type: inuse_space
Time: 2026-12-02 17:23:15 MSK
Showing nodes accounting for 1.35MB, 15.56% of 8.69MB total
Dropped 6 nodes (cum <= 0.04MB)
      flat  flat%   sum%        cum   cum%
   -1.28MB 14.73% 14.73%    -1.35MB 15.52%  compress/flate.NewWriter (inline)
    0.67MB  7.74%  6.99%     0.67MB  7.74%  compress/flate.(*fastGen).reset
   -0.57MB  6.55% 13.54%    -0.57MB  6.55%  compress/flate.newFastEnc (inline)
    0.53MB  6.07%  7.47%     0.53MB  6.07%  reflect.compiledTypelinks
    0.50MB  5.76%  1.71%     0.50MB  5.76%  compress/flate.newHuffmanEncoder (inline)
    0.50MB  5.76%  4.05%     0.50MB  5.76%  runtime.mallocgc
    0.50MB  5.76%  9.81%     0.50MB  5.76%  net/http.(*Server).trackConn
    0.50MB  5.75% 15.56%     0.50MB  5.75%  go.uber.org/zap.(*Logger).clone (inline)
         0     0% 15.56%     0.67MB  7.74%  compress/flate.(*Writer).Close (inline)
         0     0% 15.56%     0.67MB  7.74%  compress/flate.(*compressor).close
         0     0% 15.56%     0.67MB  7.74%  compress/flate.(*compressor).deflateFast
         0     0% 15.56%    -0.07MB  0.79%  compress/flate.(*compressor).init
         0     0% 15.56%     0.50MB  5.76%  compress/flate.newHuffmanBitWriter
         0     0% 15.56%     0.67MB  7.74%  compress/gzip.(*Writer).Close
         0     0% 15.56%    -1.35MB 15.52%  compress/gzip.(*Writer).Write
         0     0% 15.56%     0.53MB  6.07%  encoding/json.(*Decoder).Decode
         0     0% 15.56%     0.53MB  6.07%  encoding/json/v2.Unmarshal
         0     0% 15.56%     0.53MB  6.07%  encoding/json/v2.makeSliceArshaler.func3
         0     0% 15.56%     0.53MB  6.07%  encoding/json/v2.makeStructArshaler.func1
         0     0% 15.56%     0.53MB  6.07%  encoding/json/v2.makeStructArshaler.func3
         0     0% 15.56%     0.53MB  6.07%  encoding/json/v2.makeStructFields
         0     0% 15.56%     0.53MB  6.07%  encoding/json/v2.makeStructFields.func3
         0     0% 15.56%     0.53MB  6.07%  encoding/json/v2.unmarshalDecode
         0     0% 15.56%    -1.35MB 15.52%  fmt.Fprintln
         0     0% 15.56%    -0.82MB  9.45%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler.(*UpdateBatch).ServeHTTP
         0     0% 15.56%    -0.15MB  1.71%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler/middleware.(*Compression).Do.func1
         0     0% 15.56%     2.02MB 23.21%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler/middleware.(*Compression).Do.func1.1
         0     0% 15.56%    -0.82MB  9.45%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler/middleware.(*Logging).Do.func1
         0     0% 15.56%    -1.35MB 15.52%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler/middleware.(*compressWriter).Write
         0     0% 15.56%    -1.35MB 15.52%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler/middleware.(*loggingResponseWriter).Write
         0     0% 15.56%    -1.35MB 15.52%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler/middleware.(*responseSupportedTypeWriter).Write
         0     0% 15.56%     0.53MB  6.07%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler/request/parser/batch/update.(*JSON).Parse
         0     0% 15.56%    -1.35MB 15.52%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler/response/update.(*JSONWriter).WriteBody
         0     0% 15.56%     0.50MB  5.76%  github.com/EvgeniyAleksandrov/metrics-server/internal/server/app.(*Server).Run.func1
         0     0% 15.56%    -0.15MB  1.71%  github.com/go-chi/chi/v5.(*Mux).ServeHTTP
         0     0% 15.56%    -0.82MB  9.45%  github.com/go-chi/chi/v5.(*Mux).routeHTTP
         0     0% 15.56%     0.50MB  5.75%  go.uber.org/zap.(*Logger).Sugar (inline)
         0     0% 15.56%     0.50MB  5.75%  go.uber.org/zap.init
         0     0% 15.56%     0.50MB  5.76%  net/http.(*Server).ListenAndServe
         0     0% 15.56%     0.50MB  5.76%  net/http.(*Server).Serve
         0     0% 15.56%    -0.15MB  1.71%  net/http.(*conn).serve
         0     0% 15.56%     0.50MB  5.76%  net/http.(*conn).setState
         0     0% 15.56%    -0.15MB  1.71%  net/http.HandlerFunc.ServeHTTP
         0     0% 15.56%    -0.15MB  1.71%  net/http.serverHandler.ServeHTTP
         0     0% 15.56%     0.53MB  6.07%  reflect.(*rtype).ptrTo
         0     0% 15.56%     0.53MB  6.07%  reflect.PointerTo (inline)
         0     0% 15.56%     0.53MB  6.07%  reflect.typesByString
         0     0% 15.56%     0.50MB  5.75%  runtime.doInit (inline)
         0     0% 15.56%     0.50MB  5.75%  runtime.doInit1
         0     0% 15.56%     0.50MB  5.76%  runtime.main
         0     0% 15.56%     0.50MB  5.76%  runtime.malg
         0     0% 15.56%     0.50MB  5.77%  runtime.mcall
         0     0% 15.56%    -0.50MB  5.77%  runtime.mstart
         0     0% 15.56%    -0.50MB  5.77%  runtime.mstart0
         0     0% 15.56%    -0.50MB  5.77%  runtime.mstart1
         0     0% 15.56%     0.50MB  5.76%  runtime.newobject
         0     0% 15.56%     0.50MB  5.76%  runtime.newproc.func1
         0     0% 15.56%     0.50MB  5.76%  runtime.newproc1
         0     0% 15.56%     0.50MB  5.77%  runtime.park_m
         0     0% 15.56%     0.50MB  5.77%  runtime.systemstack
         0     0% 15.56%     0.53MB  6.07%  sync.(*Once).Do
         0     0% 15.56%     0.53MB  6.07%  sync.(*Once).doSlow


edvac@MacBook-Air-edvac metrics-server % go tool pprof -top -sample_index=alloc_space -diff_base=profiles/base.pprof profiles/result.pprof
File: main
Type: alloc_space
Time: 2026-12-02 17:23:15 MSK
Showing nodes accounting for -14518.71MB, 84.18% of 17246.87MB total
Dropped 139 nodes (cum <= 86.23MB)
      flat  flat%   sum%        cum   cum%
-5745.17MB 33.31% 33.31% -5745.17MB 33.31%  compress/flate.(*fastGen).reset
-4793.76MB 27.79% 61.11% -8577.50MB 49.73%  compress/flate.NewWriter (inline)
-2431.66MB 14.10% 75.21% -2431.66MB 14.10%  compress/flate.newFastEnc (inline)
-1163.80MB  6.75% 81.95% -3783.74MB 21.94%  compress/flate.(*compressor).init
 -192.53MB  1.12% 83.07%  -202.04MB  1.17%  github.com/EvgeniyAleksandrov/metrics-server/internal/service.(*BatchProcessor).UpdateBatch
 -165.75MB  0.96% 84.03%  -165.75MB  0.96%  compress/flate.newHuffmanEncoder (inline)
  -22.53MB  0.13% 84.16%  -188.28MB  1.09%  compress/flate.newHuffmanBitWriter
   -7.51MB 0.044% 84.20% -8936.55MB 51.82%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler.(*UpdateBatch).ServeHTTP
    3.50MB  0.02% 84.18% -8936.05MB 51.81%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler/middleware.(*Logging).Do.func1
       1MB 0.0058% 84.18% -14682.72MB 85.13%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler/middleware.(*Compression).Do.func1
   -0.50MB 0.0029% 84.18%  -134.49MB  0.78%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler/request/parser/batch/update.(*JSON).Parse
         0     0% 84.18% -5745.17MB 33.31%  compress/flate.(*Writer).Close (inline)
         0     0% 84.18% -5745.17MB 33.31%  compress/flate.(*compressor).close
         0     0% 84.18% -5745.17MB 33.31%  compress/flate.(*compressor).deflateFast
         0     0% 84.18% -5745.17MB 33.31%  compress/gzip.(*Writer).Close
         0     0% 84.18% -8577.50MB 49.73%  compress/gzip.(*Writer).Write
         0     0% 84.18%  -133.99MB  0.78%  encoding/json.(*Decoder).Decode
         0     0% 84.18%   -82.73MB  0.48%  encoding/json/v2.Unmarshal
         0     0% 84.18% -8588.50MB 49.80%  fmt.Fprintln
         0     0% 84.18%   650.90MB  3.77%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler/middleware.(*Compression).Do.func1.1
         0     0% 84.18% -8577.50MB 49.73%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler/middleware.(*compressWriter).Write
         0     0% 84.18%    -8578MB 49.74%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler/middleware.(*loggingResponseWriter).Write
         0     0% 84.18%    -8578MB 49.74%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler/middleware.(*responseSupportedTypeWriter).Write
         0     0% 84.18% -8592.01MB 49.82%  github.com/EvgeniyAleksandrov/metrics-server/internal/handler/response/update.(*JSONWriter).WriteBody
         0     0% 84.18% -14690.73MB 85.18%  github.com/go-chi/chi/v5.(*Mux).ServeHTTP
         0     0% 84.18% -8936.55MB 51.82%  github.com/go-chi/chi/v5.(*Mux).routeHTTP
         0     0% 84.18% -14734.30MB 85.43%  net/http.(*conn).serve
         0     0% 84.18% -14682.72MB 85.13%  net/http.HandlerFunc.ServeHTTP
         0     0% 84.18% -14690.73MB 85.18%  net/http.serverHandler.ServeHTTP
