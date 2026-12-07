# sheet

- Delete the frame cache (`petshop-frames` in the system's temporary folder) after changing how frames are cut out, before judging the result: frames already cut out are reused until their files are gone, and `make dev`, `make run` and any scratch copy of the app share that folder.
- Check a change to the key filter (`reel/extractor.go`) on a real video with the real ffmpeg, by counting key-tinted pixels along the outline and looking at a zoomed crop, because the tests replace ffmpeg with a stand-in and never run the filter.
