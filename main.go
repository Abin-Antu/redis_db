package main

import (
	"fmt"
	"io"
	"net"
)

func main() {
	fmt.Println("starting of the database")
	l, err := net.Listen("tcp", ":6379")
	if err != nil {
		fmt.Println("Error starting server:", err)
		return
	}
	defer l.Close()
	for {
		conn, err := l.Accept()
		if err != nil {
			fmt.Println(err)
			continue
		}
		fmt.Println("connection accpeted successfully for the timebeing", conn.RemoteAddr())
	go HandleConenction(conn)
	}
	
}
func HandleConenction(conn net.Conn) {
	defer conn.Close()
	for {

		buff := make([]byte, 1024)

		_, err := conn.Read(buff)
		if err != nil {
			if err == io.EOF{
				fmt.Println("connection closed by the client")
				break

			}
			fmt.Println("error accpeting the connection",err)
			break
			

		}
		fmt.Println(string(buff))

		conn.Write([]byte("+ok\r\n"))

	}

}
