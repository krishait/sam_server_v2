// The process that watches skillhost and starts it again (guard.cpp).
#pragma once
#include <string>

// Forks: the caller goes on as the worker, the parent stays in here, waits and
// forks the next worker when this one dies. The parent leaves only together
// with the worker: it was told to stop, or the first worker could not start.
void guard_start(int argc, char** argv, const std::string& listen);
void guard_ready();    // the worker listens: from now on it is started again
void guard_crashlog(); // SIGSEGV and the like: the calls that led there go to the log
