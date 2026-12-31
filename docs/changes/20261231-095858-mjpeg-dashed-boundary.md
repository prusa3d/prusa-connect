### Fixed
- A camera that declares its whole delimiter line as the multipart boundary, such as `boundary=--frame` with frames separated by `--frame`, now plays its MJPEG stream. Before, the live view failed with `NextPart: EOF`.
