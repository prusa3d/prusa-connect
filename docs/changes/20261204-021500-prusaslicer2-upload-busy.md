### Fixed
- A second upload to a printer that is still fetching a file now tells PrusaSlicer the printer is busy, instead of a generic server error. A printer fetches one file at a time, so wait for the first upload to finish.
