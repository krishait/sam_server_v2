#!/bin/sh
# Builds skillhost (Linux x86-64). Needs g++ (C++17), python3, binutils and the
# original libskill.so and libtask.so of the C++ gs (LIBDIR, default: this folder).
# Old C++ ABI like gs (GCC 4.4): -D_GLIBCXX_USE_CXX11_ABI=0.
# Run on the server: Ubuntu 24.04 (glibc 2.39) builds and runs it.
set -e
cd "$(dirname "$0")"
LIBDIR=${LIBDIR:-.}
CXX=${CXX:-g++}
OUT=${OUT:-skillhost}
nm -D --undefined-only "$LIBDIR/libskill.so" "$LIBDIR/libtask.so" | grep -v "@" | awk 'NF {print $NF}' | grep -v ':$' | sort -u > undef_lib.txt
# what zlib gives (libtask uses compress/uncompress unversioned): no stubs for it,
# a stub would also take gs's own calls (data_base.bytes would not unpack)
ZLIB=$($CXX -print-file-name=libz.so)
nm -D --defined-only "$ZLIB" | awk 'NF {print $NF}' | sed 's/@.*//' | sort -u > zlib_syms.txt
comm -23 undef_lib.txt zlib_syms.txt > undef_all.txt
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -Wno-unused-parameter -Wno-class-memaccess -c host.cpp -o host.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -c gsimage.cpp -o gsimage.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -c gspatch.cpp -o gspatch.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -c items.cpp -o items.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -c reward.cpp -o reward.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -Wno-unused-parameter -c tasks.cpp -o tasks.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -Wno-unused-parameter -Wno-class-memaccess -c buffs.cpp -o buffs.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -Wno-unused-parameter -Wno-class-memaccess -c learn.cpp -o learn.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -Wno-unused-parameter -Wno-class-memaccess -c transform.cpp -o transform.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -Wno-unused-parameter -Wno-class-memaccess -c world_terrain.cpp -o world_terrain.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -Wno-unused-parameter -Wno-class-memaccess -c subobj.cpp -o subobj.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -Wno-unused-parameter -Wno-class-memaccess -c pvp.cpp -o pvp.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -Wno-unused-parameter -Wno-class-memaccess -c side.cpp -o side.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -Wno-unused-parameter -Wno-class-memaccess -c duel.cpp -o duel.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -Wno-unused-parameter -Wno-class-memaccess -c fury.cpp -o fury.o
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -fPIE -Wall -c guard.cpp -o guard.o
python3 gen_stubs.py host.o gsimage.o gspatch.o items.o reward.o tasks.o buffs.o learn.o transform.o world_terrain.o subobj.o pvp.o side.o duel.o fury.o guard.o
$CXX -c stubs.s -o stubs.o
$CXX -pie -rdynamic -o "$OUT" host.o gsimage.o gspatch.o items.o reward.o tasks.o buffs.o learn.o transform.o world_terrain.o subobj.o pvp.o side.o duel.o fury.o guard.o stubs.o -L"$LIBDIR" -lskill -ltask -Wl,--no-as-needed -lz -Wl,-rpath,'$ORIGIN' -ldl
# growthhost: the player code of gs for the progression systems (its own
# program: it loads libskill.so and libtask.so of the gs folder at start)
$CXX -std=c++17 -D_GLIBCXX_USE_CXX11_ABI=0 -O2 -g -Wall -Wno-unused-parameter -o "$(dirname "$OUT")/${GROWTHHOST:-growthhost}" growthhost.cpp gsimage.cpp gspatch.cpp -rdynamic -ldl -Wl,--no-as-needed -lz -lm -Wl,--as-needed
rm -f host.o gsimage.o gspatch.o items.o reward.o tasks.o buffs.o learn.o transform.o world_terrain.o subobj.o pvp.o side.o duel.o fury.o guard.o stubs.o stubs.s undef_all.txt undef_lib.txt zlib_syms.txt
echo "built $OUT"
