### Added
- An XL reports its enclosure fan speed and filter use in device state.
  Read `/enclosure/fan_rpm` for revolutions per minute and
  `/enclosure/filter_time_used_s` for seconds of filter use.

### Fixed
- XL enclosure readings no longer stay stale when the server is too busy to take every update
