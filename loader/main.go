// Command loader migrates the legacy per-entry YAML/BibTeX bibliography
// (github.com/sam-caldwell/bibliography) into MongoDB. It resolves the source
// (a git URL is shallow-cloned; a local path is used in place), parses the
// .bib file, transforms each entry onto the mongo-bib schema, and upserts the
// result. Upserts make the whole run idempotent, so it is safe to re-run.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/sam-caldwell/mongo-bib/loader/internal/bibtex"
	"github.com/sam-caldwell/mongo-bib/loader/internal/loader"
)

func main() {
	source := flag.String("source", "https://github.com/sam-caldwell/bibliography", "git URL (shallow-cloned) or local path to the legacy bibliography repo")
	bibPath := flag.String("bib", "data/library.bib", "path to the .bib file within the source")
	uri := flag.String("mongo-uri", envOr("MONGODB_URI", "mongodb://localhost:27017/?directConnection=true"), "MongoDB connection URI")
	dbName := flag.String("db", envOr("DB_NAME", "bibliography"), "target database name")
	dryRun := flag.Bool("dry-run", false, "parse and transform without writing to MongoDB")
	flag.Parse()

	dir, cleanup, err := resolveSource(*source)
	if err != nil {
		log.Fatalf("resolve source: %v", err)
	}
	defer cleanup()

	bibFile := filepath.Join(dir, *bibPath)
	raw, err := os.ReadFile(bibFile)
	if err != nil {
		log.Fatalf("read %s: %v", bibFile, err)
	}
	entries, err := bibtex.Parse(string(raw))
	if err != nil {
		log.Fatalf("parse bibtex: %v", err)
	}
	log.Printf("parsed %d entries from %s", len(entries), bibFile)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	var db *mongo.Database
	var client *mongo.Client
	if !*dryRun {
		client, err = mongo.Connect(options.Client().ApplyURI(*uri))
		if err != nil {
			log.Fatalf("mongo connect: %v", err)
		}
		pingCtx, pingCancel := context.WithTimeout(ctx, 10*time.Second)
		defer pingCancel()
		if err := client.Ping(pingCtx, nil); err != nil {
			log.Fatalf("mongo ping: %v", err)
		}
		defer func() { _ = client.Disconnect(context.Background()) }()
		db = client.Database(*dbName)
		log.Printf("connected: %s/%s", *uri, *dbName)
	} else {
		log.Printf("dry-run: no MongoDB writes")
	}

	l := loader.New(db, *dryRun)
	if err := l.Load(ctx, entries); err != nil {
		log.Fatalf("load: %v", err)
	}

	s := l.Stats()
	log.Printf("done: entries=%d (demoted_to_misc=%d) people=%d journals=%d publishers=%d addresses=%d",
		s.Entries, s.Demoted, s.Authors, s.Journals, s.Publishers, s.Addresses)
}

// resolveSource returns a local directory for the source. A git URL is shallow
// cloned into a temp dir (cleaned up on return); a local path is used in place.
func resolveSource(source string) (dir string, cleanup func(), err error) {
	noop := func() {}
	if isGitURL(source) {
		tmp, err := os.MkdirTemp("", "biblegacy-*")
		if err != nil {
			return "", noop, err
		}
		cmd := exec.Command("git", "clone", "--depth", "1", source, tmp)
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		if err := cmd.Run(); err != nil {
			_ = os.RemoveAll(tmp)
			return "", noop, fmt.Errorf("git clone: %w", err)
		}
		return tmp, func() { _ = os.RemoveAll(tmp) }, nil
	}
	info, err := os.Stat(source)
	if err != nil {
		return "", noop, err
	}
	if !info.IsDir() {
		return "", noop, fmt.Errorf("%s is not a directory", source)
	}
	return source, noop, nil
}

func isGitURL(s string) bool {
	return strings.HasPrefix(s, "http://") ||
		strings.HasPrefix(s, "https://") ||
		strings.HasPrefix(s, "git@") ||
		strings.HasSuffix(s, ".git")
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
