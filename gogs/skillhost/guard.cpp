// A crash in libskill.so must not leave a line without combat until somebody
// looks: skillhost is two processes. The first one (the pid the start scripts
// know) has nothing loaded and only waits; the second one, "sk-worker" in ps,
// does the work. gogs connects again by itself and registers everybody anew.
#include "guard.h"

#include <execinfo.h>
#include <signal.h>
#include <sys/prctl.h>
#include <sys/wait.h>
#include <unistd.h>

#include <algorithm>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <ctime>

static int g_readyFd = -1;

static const char* stamp() {
  static char b[32];
  time_t t = time(nullptr);
  strftime(b, sizeof b, "%Y/%m/%d %H:%M:%S", localtime(&t));
  return b;
}

// ps, pgrep and pkill by the name skillhost must find the first process only:
// scripts count them and stop them by that.
static void rename(int argc, char** argv, const std::string& listen) {
  prctl(PR_SET_NAME, "sk-worker");
  char *from = argv[0], *to = argv[0];
  for (int i = 0; i < argc && argv[i] == to; i++) to += strlen(argv[i]) + 1;
  size_t n = to - from;
  std::string name = "sk-worker " + listen;
  memset(from, 0, n);
  memcpy(from, name.data(), std::min(name.size(), n - 1));
}

[[noreturn]] static void leaveBy(int sig) {
  signal(sig, SIG_DFL);
  raise(sig);
  sigset_t s;
  sigemptyset(&s);
  sigaddset(&s, sig);
  sigprocmask(SIG_UNBLOCK, &s, nullptr);
  _exit(128 + sig);
}

void guard_start(int argc, char** argv, const std::string& listen) {
  sigset_t set, was;
  sigemptyset(&set);
  for (int s : {SIGTERM, SIGINT, SIGHUP, SIGQUIT, SIGCHLD}) sigaddset(&set, s);
  sigprocmask(SIG_BLOCK, &set, &was);
  signal(SIGCHLD, SIG_DFL);
  bool worked = false;
  int delay = 0;
  for (int number = 2;; number++) {
    int fd[2];
    if (pipe(fd) < 0) { perror("skillhost: pipe"); exit(1); }
    pid_t self = getpid(), pid = fork();
    if (pid < 0) { perror("skillhost: fork"); exit(1); }
    if (pid == 0) {
      prctl(PR_SET_PDEATHSIG, SIGKILL);
      if (getppid() != self) _exit(1);
      close(fd[0]);
      g_readyFd = fd[1];
      sigprocmask(SIG_SETMASK, &was, nullptr);
      rename(argc, argv, listen);
      return;
    }
    close(fd[1]);
    time_t since = time(nullptr);
    int st = 0;
    while (waitpid(pid, &st, WNOHANG) != pid) {
      int sig = sigwaitinfo(&set, nullptr);
      if (sig <= 0 || sig == SIGCHLD) continue;
      kill(pid, SIGKILL);  // it keeps nothing that has to be saved
      waitpid(pid, &st, 0);
      leaveBy(sig);
    }
    char c;
    worked |= read(fd[0], &c, 1) == 1;
    close(fd[0]);
    if (WIFSIGNALED(st) && (WTERMSIG(st) == SIGTERM || WTERMSIG(st) == SIGINT)) leaveBy(WTERMSIG(st));
    if (!worked) exit(WIFEXITED(st) ? WEXITSTATUS(st) : 1);  // wrong files or a busy port: the script has to see it
    long ran = time(nullptr) - since;
    delay = ran > 60 ? 1 : std::min(std::max(delay * 2, 1), 30);
    if (WIFSIGNALED(st))
      fprintf(stderr, "skillhost: %s the worker died of signal %d (%s) after %ld s%s, start %d in %d s\n", stamp(), WTERMSIG(st),
              strsignal(WTERMSIG(st)), ran, WCOREDUMP(st) ? ", core dumped" : "", number, delay);
    else
      fprintf(stderr, "skillhost: %s the worker ended with %d after %ld s, start %d in %d s\n", stamp(), WEXITSTATUS(st), ran, number, delay);
    timespec till;
    clock_gettime(CLOCK_MONOTONIC, &till);
    till.tv_sec += delay;
    for (;;) {
      timespec now;
      clock_gettime(CLOCK_MONOTONIC, &now);
      long ms = (till.tv_sec - now.tv_sec) * 1000 + (till.tv_nsec - now.tv_nsec) / 1000000;
      if (ms <= 0) break;
      timespec left{ms / 1000, ms % 1000 * 1000000};
      int sig = sigtimedwait(&set, nullptr, &left);
      if (sig > 0 && sig != SIGCHLD) leaveBy(sig);
    }
  }
}

void guard_ready() {
  if (g_readyFd < 0) return;
  if (write(g_readyFd, "1", 1) != 1) perror("skillhost: guard");
  close(g_readyFd);
  g_readyFd = -1;
}

static void crashed(int sig, siginfo_t* si, void*) {
  alarm(3);  // whatever hangs below, the process ends
  char b[160];
  int n = snprintf(b, sizeof b, "skillhost: %s signal %d (%s) at %p, the calls:\n", stamp(), sig, strsignal(sig), si->si_addr);
  if (write(2, b, n) < 0) _exit(1);
  void* at[48];
  backtrace_symbols_fd(at, backtrace(at, 48), 2);
  raise(sig);  // SA_RESETHAND: the default way, with the core file if there are any
}

void guard_crashlog() {
  static char stack[1 << 16];  // an overflow of the stack leaves no room on it
  stack_t ss{};
  ss.ss_sp = stack;
  ss.ss_size = sizeof stack;
  sigaltstack(&ss, nullptr);
  void* at[2];
  backtrace(at, 2);  // loads what it needs now
  struct sigaction sa{};
  sa.sa_sigaction = crashed;
  sa.sa_flags = SA_SIGINFO | SA_ONSTACK | SA_RESETHAND;
  for (int s : {SIGSEGV, SIGBUS, SIGFPE, SIGILL, SIGABRT}) sigaction(s, &sa, nullptr);
}
