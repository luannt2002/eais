package pipeline

import (
	"context"
	"sync"

	"github.com/luannt2002/eais/core/contracts"
)

const maxParallelMedia = 4

func (a *Ask) extractMediaParallel(ctx context.Context, question string, fileAtts, audioAtts, imageAtts []contracts.Attachment) ([]contracts.MediaObservation, error) {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	fileOut := make([]contracts.MediaObservation, len(fileAtts))
	audioOut := make([]contracts.MediaObservation, len(audioAtts))
	var imageOut []contracts.MediaObservation

	sem := make(chan struct{}, maxParallelMedia)
	var wg sync.WaitGroup
	var errOnce sync.Once
	var firstErr error
	recordErr := func(err error) {
		if err == nil {
			return
		}
		errOnce.Do(func() {
			firstErr = err
			cancel()
		})
	}

	for i, fatt := range fileAtts {
		wg.Add(1)
		go func(idx int, att contracts.Attachment) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if runCtx.Err() != nil {
				return
			}
			obs, err := a.Deps.FileExtractor.ExtractFile(runCtx, att)
			if err != nil {
				recordErr(err)
				return
			}
			fileOut[idx] = obs
		}(i, fatt)
	}
	for i, aatt := range audioAtts {
		wg.Add(1)
		go func(idx int, att contracts.Attachment) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if runCtx.Err() != nil {
				return
			}
			obs, err := a.Deps.Audio.Transcribe(runCtx, att)
			if err != nil {
				recordErr(err)
				return
			}
			audioOut[idx] = obs
		}(i, aatt)
	}
	if len(imageAtts) > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if runCtx.Err() != nil {
				return
			}
			obs, err := a.Deps.Vision.Extract(runCtx, question, imageAtts)
			if err != nil {
				recordErr(err)
				return
			}
			imageOut = obs
		}()
	}

	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	out := make([]contracts.MediaObservation, 0, len(fileOut)+len(audioOut)+len(imageOut))
	out = append(out, fileOut...)
	out = append(out, audioOut...)
	out = append(out, imageOut...)
	return out, nil
}
