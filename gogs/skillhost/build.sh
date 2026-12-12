#!/bin/sh
# Builds skillhost (Linux x86-64). Needs g++ (C++17), python3, binutils and the
# original libskill.so of the C++ gs (LIBDIR, default: this folder).
# Old C++ ABI like gs (GCC 4.4): -D_GLIBCXX_USE_CXX11_ABI=0.
# Run on the server: Ubuntu 24.04 (glibc 2.39) builds and runs it.
set -e
cd "$(dirname "$0")"
LIBDIR=${LIBDIR:-.}
CXX=${CXX:-g++}
OUT=${OUT:-skillhost}
nm -D --undefined-only "$LIBDIR/libskill.so" | grep -v "@" | awk '{print $NF}' > undef_all.txt
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -Wno-unused-parameter -Wno-class-memaccess -c host.cpp -o host.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -c gsimage.cpp -o gsimage.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -c items.cpp -o items.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -c reward.cpp -o reward.o
python3 gen_stubs.py host.o
$CXX -c stubs.s -o stubs.o
$CXX -pie -rdynamic -o "$OUT" host.o gsimage.o items.o reward.o stubs.o -L"$LIBDIR" -lskill -Wl,--no-as-needed -lz -Wl,-rpath,'$ORIGIN' -ldl
rm -f host.o gsimage.o items.o reward.o stubs.o stubs.s undef_all.txt
echo "built $OUT"
