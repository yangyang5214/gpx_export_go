package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yangyang5214/gpx-export-go/internal/garmin"
	"github.com/spf13/cobra"
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "gpx-export-go",
		Short: "Export Garmin Connect activities as FIT files",
	}

	rootCmd.AddCommand(newGarminCmd())

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newGarminCmd() *cobra.Command {
	var (
		user         string
		pwd          string
		isCN         bool
		year         int
		activityType string
		outDir       string
		workers      int
		limit        int
	)

	cmd := &cobra.Command{
		Use:   "garmin",
		Short: "Download activities from Garmin Connect",
		RunE: func(cmd *cobra.Command, args []string) error {
			if pwd == "" {
				pwd = os.Getenv("GARMIN_PASSWORD")
			}
			if pwd == "" {
				return fmt.Errorf("password required: use --pwd or set GARMIN_PASSWORD env var")
			}

			domain := "garmin.com"
			if isCN {
				domain = "garmin.cn"
			}

			secretPath := ".garth_" + user

			client := garmin.NewClient(domain)

			// Login or load cached tokens
			if _, err := os.Stat(filepath.Join(secretPath, "oauth2_token.json")); os.IsNotExist(err) {
				fmt.Println("Logging in...")
				oauth1, oauth2, err := garmin.Login(user, pwd, domain, func() string {
					fmt.Print("Enter MFA code: ")
					var code string
					fmt.Scanln(&code)
					return code
				})
				if err != nil {
					return fmt.Errorf("login failed: %w", err)
				}
				client.SetTokens(oauth1, oauth2)
				if err := client.Dump(secretPath); err != nil {
					return fmt.Errorf("failed to save tokens: %w", err)
				}
				fmt.Println("Login successful, tokens saved.")
			} else {
				fmt.Println("Loading cached tokens...")
				if err := client.Load(secretPath); err != nil {
					return fmt.Errorf("failed to load tokens: %w", err)
				}
				if err := client.RefreshOAuth2(); err != nil {
					fmt.Printf("Token refresh failed, re-logging in: %v\n", err)
					oauth1, oauth2, err := garmin.Login(user, pwd, domain, func() string {
						fmt.Print("Enter MFA code: ")
						var code string
						fmt.Scanln(&code)
						return code
					})
					if err != nil {
						return fmt.Errorf("login failed: %w", err)
					}
					client.SetTokens(oauth1, oauth2)
					if err := client.Dump(secretPath); err != nil {
						return fmt.Errorf("failed to save tokens: %w", err)
					}
				}
			}

			if err := os.MkdirAll(outDir, 0755); err != nil {
				return fmt.Errorf("failed to create output dir: %w", err)
			}

			downloadedIDs := getDownloadedIDs(outDir)
			fmt.Printf("Already downloaded: %d activities\n", len(downloadedIDs))

			var at garmin.ActivityType
			if activityType != "" {
				at = garmin.ActivityType(activityType)
			}
			maxN := limit
			if maxN < 0 {
				return fmt.Errorf("--limit must be >= 0 (0 means no limit)")
			}
			activityIDs, err := client.GetActivityIDList(year, at, maxN)
			if err != nil {
				return fmt.Errorf("failed to get activity list: %w", err)
			}
			fmt.Printf("Total activities: %d\n", len(activityIDs))

			downloadedSet := make(map[string]bool)
			for _, id := range downloadedIDs {
				downloadedSet[id] = true
			}
			var newIDs []string
			for _, id := range activityIDs {
				if !downloadedSet[id] {
					newIDs = append(newIDs, id)
				}
			}
			fmt.Printf("New activities to download: %d\n", len(newIDs))

			if workers <= 0 {
				workers = 5
			}

			startTime := time.Now()
			downloadAll(client, newIDs, outDir, workers)
			fmt.Printf("Download finished. Elapsed: %v\n", time.Since(startTime))
			return nil
		},
	}

	cmd.Flags().StringVarP(&user, "user", "u", "", "Garmin account email (required)")
	cmd.Flags().StringVarP(&pwd, "pwd", "p", "", "Garmin account password (or set GARMIN_PASSWORD env var)")
	cmd.Flags().BoolVar(&isCN, "is-cn", false, "Use garmin.cn (Chinese accounts)")
	cmd.Flags().IntVar(&year, "year", 0, "Filter by year (e.g. 2024)")
	cmd.Flags().StringVar(&activityType, "activity-type", "", "Activity type: cycling, running, or walking")
	cmd.Flags().StringVar(&outDir, "out", "garmin_export_out", "Output directory")
	cmd.Flags().IntVar(&workers, "workers", 5, "Number of concurrent download workers")
	cmd.Flags().IntVar(&limit, "limit", 50, "Max activities to export (0 = all, default newest-first)")
	cmd.MarkFlagRequired("user")

	return cmd
}

func getDownloadedIDs(folder string) []string {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil
	}
	var ids []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".fit") {
			ids = append(ids, strings.TrimSuffix(e.Name(), ".fit"))
		}
	}
	return ids
}

func downloadAll(client *garmin.Client, ids []string, folder string, workers int) {
	if len(ids) == 0 {
		return
	}

	var (
		wg       sync.WaitGroup
		idCh     = make(chan string, len(ids))
		doneCnt  atomic.Int64
		total    = int64(len(ids))
		errCount atomic.Int64
	)

	for _, id := range ids {
		idCh <- id
	}
	close(idCh)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range idCh {
				if err := downloadActivity(client, id, folder); err != nil {
					fmt.Fprintf(os.Stderr, "Failed to download activity %s: %v\n", id, err)
					errCount.Add(1)
				}
				n := doneCnt.Add(1)
				if n%10 == 0 || n == total {
					fmt.Printf("Progress: %d/%d\n", n, total)
				}
			}
		}()
	}

	wg.Wait()

	if ec := errCount.Load(); ec > 0 {
		fmt.Printf("Completed with %d errors out of %d activities\n", ec, total)
	}
}

func downloadActivity(client *garmin.Client, activityID, folder string) error {
	data, err := client.Download(fmt.Sprintf("/download-service/files/activity/%s", activityID))
	if err != nil {
		return err
	}

	zipPath := filepath.Join(folder, activityID+".zip")
	if err := os.WriteFile(zipPath, data, 0644); err != nil {
		return err
	}

	if err := extractFit(zipPath, folder, activityID); err != nil {
		os.Remove(zipPath)
		return err
	}
	os.Remove(zipPath)
	return nil
}

func extractFit(zipPath, folder, activityID string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		if !strings.HasSuffix(f.Name, "_ACTIVITY.fit") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		outPath := filepath.Join(folder, activityID+".fit")
		outFile, err := os.Create(outPath)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(outFile, rc)
		outFile.Close()
		rc.Close()
		if err != nil {
			return err
		}
		return nil
	}
	return fmt.Errorf("no _ACTIVITY.fit found in zip for activity %s", activityID)
}
