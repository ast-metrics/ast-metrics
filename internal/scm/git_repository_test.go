package scm

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFindGitRoot(t *testing.T) {
	// Test case where .git directory is found
	t.Run("finds .git directory", func(t *testing.T) {
		// Setup a temporary directory with a .git directory inside
		tmpDir := t.TempDir()

		gitDir := filepath.Join(tmpDir, ".git")
		err := os.Mkdir(gitDir, 0755)
		if err != nil {
			t.Fatal(err)
		}

		got, err := FindGitRoot(tmpDir)
		if err != nil {
			t.Fatalf("findGitRoot() error = %v", err)
		}
		if got != tmpDir {
			t.Errorf("findGitRoot() = %v, want %v", got, tmpDir)
		}
	})

	// Test case where no .git directory is found
	t.Run("does not find .git directory", func(t *testing.T) {
		// A temp directory may itself live below a repository (for example when
		// TMPDIR points into a checkout), so use the filesystem root as the one
		// path whose ancestors cannot contain another .git entry.
		volumeRoot := filepath.VolumeName(os.TempDir()) + string(filepath.Separator)
		_, err := FindGitRoot(volumeRoot)
		if err == nil {
			t.Fatal("Expected error, got nil")
		}
		if !strings.Contains(err.Error(), "no git repository found") {
			t.Errorf("Unexpected error message: %v", err)
		}
	})
}

// testRepository is a throwaway repository, isolated from the user and system
// git configuration so a test result does not depend on the machine.
type testRepository struct {
	t    *testing.T
	path string
	env  []string
}

func newTestRepository(t *testing.T) *testRepository {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on PATH")
	}

	parent := t.TempDir()
	hooks := filepath.Join(parent, "unused-hooks")
	if err := os.Mkdir(hooks, 0o755); err != nil {
		t.Fatal(err)
	}

	repo := &testRepository{
		t:    t,
		path: filepath.Join(parent, "repo"),
		env: append(os.Environ(),
			// Point at a path that does not exist: an absent file is an empty
			// configuration, whatever the platform.
			"GIT_CONFIG_GLOBAL="+filepath.Join(parent, "absent"),
			"GIT_CONFIG_SYSTEM="+filepath.Join(parent, "absent"),
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_CONFIG_COUNT=2",
			"GIT_CONFIG_KEY_0=commit.gpgsign", "GIT_CONFIG_VALUE_0=false",
			"GIT_CONFIG_KEY_1=core.hooksPath", "GIT_CONFIG_VALUE_1="+hooks,
		),
	}

	repo.git(parent, "init", "-q", "-b", "main", "repo")
	return repo
}

func (repo *testRepository) git(dir string, args ...string) {
	repo.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = repo.env
	if out, err := cmd.CombinedOutput(); err != nil {
		repo.t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
}

// write puts content in the repository, without committing it.
func (repo *testRepository) write(name, content string) {
	repo.t.Helper()
	if err := os.WriteFile(filepath.Join(repo.path, name), []byte(content), 0o644); err != nil {
		repo.t.Fatal(err)
	}
}

// commit adds a file and records it under the given identity.
func (repo *testRepository) commit(name, email, file string) {
	repo.t.Helper()
	repo.write(file, file)
	identity := []string{
		"GIT_AUTHOR_NAME=" + name, "GIT_AUTHOR_EMAIL=" + email,
		"GIT_COMMITTER_NAME=" + name, "GIT_COMMITTER_EMAIL=" + email,
	}
	previous := repo.env
	repo.env = append(append([]string{}, previous...), identity...)
	defer func() { repo.env = previous }()

	repo.git(repo.path, "add", "-A")
	repo.git(repo.path, "commit", "-q", "-m", "add "+file)
}

func TestListAllCommitsSince(t *testing.T) {
	repo := newTestRepository(t)

	// Two addresses and two spellings of the same person, plus a name holding
	// the character the log format used to rely on as a separator.
	repo.write(".mailmap", "Jane | Doe <jane@example.com> <jane.doe@corp.example.com>\n"+
		"Jane | Doe <jane@example.com> Jane D <jane@example.com>\n")

	repo.commit("Jane D", "jane@example.com", "first.txt")
	repo.commit("Jane Doe", "jane.doe@corp.example.com", "second.txt")

	repository := GitRepository{Path: repo.path}
	commits, err := repository.ListAllCommitsSince("1970-01-01")
	if err != nil {
		t.Fatalf("ListAllCommitsSince() error = %v", err)
	}

	if len(commits) != 2 {
		t.Fatalf("expected 2 commits, got %d: %+v", len(commits), commits)
	}

	for _, c := range commits {
		if c.Author != "Jane | Doe" {
			t.Errorf("expected the mailmap author %q, got %q", "Jane | Doe", c.Author)
		}
		if c.Email != "jane@example.com" {
			t.Errorf("expected the mailmap address %q, got %q", "jane@example.com", c.Email)
		}
		if c.Hash == "" {
			t.Error("expected a commit hash")
		}
		if c.Timestamp == 0 {
			t.Error("expected a commit timestamp")
		}
	}

	files := slices.Concat(commits[0].Files, commits[1].Files)
	slices.Sort(files)
	// The .mailmap addition rides along with the first commit.
	want := []string{".mailmap", "first.txt", "second.txt"}
	if !slices.Equal(files, want) {
		t.Errorf("expected files %v, got %v", want, files)
	}
}
