package main

func main() {
	var value int
	start := make(chan struct{})
	done := make(chan struct{}, 2)
	for range 2 {
		go func() {
			<-start
			value++
			done <- struct{}{}
		}()
	}
	close(start)
	<-done
	<-done
	_ = value
}
