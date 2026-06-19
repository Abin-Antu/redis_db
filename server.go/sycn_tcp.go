package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"strconv"

	"github.com/Abin-Antu/redis_db/config"
)



	
	func readCommand(c net.Conn) (string, error) {
		// TODO: Max read in one shot is 512 bytes
		// To allow input > 512 bytes, then repeated read until
		// we get EOF or designated delimiter
		var buf []byte = make([]byte, 512)
		n, err := c.Read(buf[:])
		if err != nil {
			return "", err
		}
		return string(buf[:n]), nil
}
func respond(cmd string, c net.Conn){
	if _, err := c.Write([]byte(cmd)); err != nil {
			return err
		}
		return nil
	
}
	



func RunSyncTcpServer() {
	var con_clinets int =0
	
	fmt.Println("starting of the server",config.Host,config.Port)
	// listten in the corresponding port
	lsnr, err := net.Listen("tcp", config.Host+":"+strconv.Itoa(config.Port))
	if err != nil {
		panic(err)
	}
	defer lsnr.Close()
	for {
		c, err := lsnr.Accept()
		
		con_clinets += 1
		log.Println("client connected with remote adrees",c.RemoteAddr())
		if err != nil {
			fmt.Println(err)
			continue
		}
		fmt.Println("connection accpeted successfully for the timebeing", c.RemoteAddr())
		
		for{
			cmd,err :=readCommand(c)
			if err!= nil{
				c.Close()
				con_clinets -= 1
				log.Println(" the coneection is closed with the clined ",c,c.RemoteAddr())
				if err == io.EOF{
					break
				}
				log.Println(err)
				log.Println("command", cmd)
				if err = respond(cmd, c); err != nil {
				log.Print("err write:", err)
							}
			}
		}
	
	}
	
}
