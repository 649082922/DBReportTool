package gui

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	maxArchiveFileSize = int64(512 << 20)
	maxArchiveTotal    = int64(4 << 30)
)

var collectorArchiveRe = regexp.MustCompile(`(?i)^(.*?)(\d)_\d{8}\.(tar\.gz|tgz|tar)$`)

func archiveNameParts(name string) []string {
	return collectorArchiveRe.FindStringSubmatch(name)
}

// extractCollectorArchive 把采集包安全解压到用户缓存目录。缓存键包含完整路径、
// 文件大小和修改时间，包更新后会自动生成新缓存。
func extractCollectorArchive(archivePath string) (string, error) {
	info, err := os.Stat(archivePath)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(archivePath)
	if err != nil {
		return "", err
	}
	cacheBase, err := os.UserCacheDir()
	if err != nil {
		cacheBase = os.TempDir()
	}
	cacheBase = filepath.Join(cacheBase, "DBReportTool", "archives")
	if err := os.MkdirAll(cacheBase, 0o755); err != nil {
		return "", err
	}
	keyData := fmt.Sprintf("%s|%d|%d", strings.ToLower(abs), info.Size(), info.ModTime().UnixNano())
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(keyData)))[:24]
	dest := filepath.Join(cacheBase, key)
	ready := filepath.Join(dest, ".ready")
	if st, err := os.Stat(ready); err == nil && !st.IsDir() {
		return dest, nil
	}

	tmp, err := os.MkdirTemp(cacheBase, key+".tmp-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	if err := untarCollector(archivePath, tmp); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(tmp, ".ready"), []byte("ok\n"), 0o644); err != nil {
		return "", err
	}
	// dest 只能是专用缓存目录下的哈希子目录。
	if filepath.Dir(dest) != filepath.Clean(cacheBase) {
		return "", fmt.Errorf("非法缓存路径")
	}
	_ = os.RemoveAll(dest)
	if err := os.Rename(tmp, dest); err != nil {
		return "", err
	}
	return dest, nil
}

func untarCollector(archivePath, dest string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	var reader io.Reader = f
	lower := strings.ToLower(archivePath)
	if strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz") {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return fmt.Errorf("gzip 无法读取：%w", err)
		}
		defer gz.Close()
		reader = gz
	}

	tr := tar.NewReader(reader)
	var total int64
	files := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("tar 数据不完整：%w", err)
		}
		clean := filepath.Clean(filepath.FromSlash(h.Name))
		if clean == "." {
			continue
		}
		if filepath.IsAbs(clean) || filepath.VolumeName(clean) != "" || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("包内包含非法路径 %q", h.Name)
		}
		target := filepath.Join(dest, clean)
		rel, err := filepath.Rel(dest, target)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("包内路径越界 %q", h.Name)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if h.Size < 0 || h.Size > maxArchiveFileSize || total+h.Size > maxArchiveTotal {
				return fmt.Errorf("包内文件过大 %q", h.Name)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
			if err != nil {
				return err
			}
			_, copyErr := io.CopyN(out, tr, h.Size)
			closeErr := out.Close()
			if copyErr != nil {
				return fmt.Errorf("包内文件截断 %q：%w", h.Name, copyErr)
			}
			if closeErr != nil {
				return closeErr
			}
			total += h.Size
			files++
		default:
			// 忽略符号链接、硬链接及设备节点，避免包内容访问缓存目录之外。
		}
	}
	if files == 0 {
		return fmt.Errorf("空采集包")
	}
	return nil
}
