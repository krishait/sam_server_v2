// Command wdb2sqlite migrates a UENET::DBIMPL dbdata directory into a SAM db_v2 SQLite database
// and optionally verifies 100% row-by-row byte equality.
package main

import (
	"flag"
	"log"
	"os"

	"samnet/internal/migrate"
)

func main() {
	srcDir := flag.String("src", "", "Source dbdata directory (read-only)")
	dstDB := flag.String("dst", "", "Destination SQLite database path")
	verify := flag.Bool("verify", true, "Verify all migrated rows byte-for-byte after commit")
	flag.Parse()

	if *srcDir == "" || *dstDB == "" {
		flag.Usage()
		os.Exit(2)
	}

	res, err := migrate.ImportWDBToNewFile(*srcDir, *dstDB, *verify)
	if err != nil {
		log.Fatalf("%v", err)
	}
	for _, w := range res.Warnings {
		log.Printf("NOTE: %s", w)
	}
	if res.Verified {
		log.Printf("VERIFIED 100%%: %d records across %d tables match byte-for-byte", res.Rows, res.Tables)
	}
	log.Printf("Migrated %d rows into %s in %dms", res.Rows, res.OutputPath, res.DurationMS)
}
