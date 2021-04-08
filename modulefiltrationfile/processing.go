package modulefiltrationfile

/*
* Модуль выполняющий фильтрацию файлов сетевого трафика
* */

import (
	"encoding/json"
	"fmt"
	"os"
	"path"

	"ISEMS-NIH_slave/common"
	"ISEMS-NIH_slave/configure"
	"ISEMS-NIH_slave/savemessageapp"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcap"
	"github.com/google/gopacket/pcapgo"
)

//ChanDone содержит информацию о завершенной задаче
type chanDone struct {
	ClientID, TaskID, DirectoryName, TypeProcessing string
}

//ProcessingFiltration выполняет фильтрацию сет. трафика
func ProcessingFiltration(
	cwtResText chan<- configure.MsgWsTransmission,
	sma *configure.StoreMemoryApplication,
	saveMessageApp *savemessageapp.PathDirLocationLogFiles,
	clientID, taskID, rootDirStoringFiles string) {

	np := common.NotifyParameters{
		ClientID: clientID,
		TaskID:   taskID,
		ChanRes:  cwtResText,
	}
	fn := "ProcessingFiltration"

	d := "источник сообщает - задача инициализирована, идет поиск файлов удовлетворяющих параметрам фильтрации"
	if err := np.SendMsgNotify("info", "filtration control", d, "start"); err != nil {
		saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
			Description: fmt.Sprint(err),
			FuncName:    fn,
		})
	}

	//строим список файлов удовлетворяющих параметрам фильтрации
	if err := getListFilesForFiltering(sma, clientID, taskID, saveMessageApp); err != nil {
		saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
			Description: fmt.Sprint(err),
			FuncName:    fn,
		})

		d := "источник сообщает - невозможно создать список файлов удовлетворяющий параметрам фильтрации"
		if err := np.SendMsgNotify("danger", "filtration control", d, "stop"); err != nil {
			saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
				Description: fmt.Sprint(err),
				FuncName:    fn,
			})
		}

		//отправляем ответ на снятие задачи
		if err := sendMsgTypeFilteringRefused(cwtResText, clientID, taskID); err != nil {
			saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
				Description: fmt.Sprint(err),
				FuncName:    fn,
			})
		}

		//удаляем задачу
		sma.DelTaskFiltration(clientID, taskID)

		return
	}

	//получаем информацию о выполняемой задачи
	info, err := sma.GetInfoTaskFiltration(clientID, taskID)
	if err != nil {
		saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
			Description: fmt.Sprintf("incorrect parameters for filtering (client ID: %v, task ID: %v)", clientID, taskID),
			FuncName:    fn,
		})

		d := "источник сообщает - невозможно начать выполнение фильтрации, принят некорректный идентификатор клиента или задачи"
		if err := np.SendMsgNotify("danger", "filtration control", d, "stop"); err != nil {
			saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
				Description: fmt.Sprint(err),
				FuncName:    fn,
			})
		}

		//отправляем ответ на снятие задачи
		if err := sendMsgTypeFilteringRefused(cwtResText, clientID, taskID); err != nil {
			saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
				Description: fmt.Sprint(err),
				FuncName:    fn,
			})
		}

		//удаляем задачу
		sma.DelTaskFiltration(clientID, taskID)

		return
	}

	//проверяем количество файлов которые не были найдены при поиске их по индексам
	if info.NumberErrorProcessedFiles > 0 {
		d := "источник сообщает - внимание, фильтрация выполняется по файлам полученным при поиске по индексам. Однако, на диске были найдены не все файлы, перечисленные в индексах"
		if err := np.SendMsgNotify("warning", "filtration control", d, "start"); err != nil {
			saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
				Description: fmt.Sprint(err),
				FuncName:    fn,
			})
		}
	}

	//поверяем количество файлов по которым необходимо выполнить фильтрацию
	if info.NumberFilesMeetFilterParameters == 0 {
		d := "источник сообщает - внимание, фильтрация остановлена так как не найдены файлы удовлетворяющие заданным параметрам"
		if err := np.SendMsgNotify("warning", "filtration control", d, "stop"); err != nil {
			saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
				Description: fmt.Sprint(err),
				FuncName:    fn,
			})
		}

		//отправляем ответ на снятие задачи
		if err := sendMsgTypeFilteringRefused(cwtResText, clientID, taskID); err != nil {
			saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
				Description: fmt.Sprint(err),
				FuncName:    fn,
			})
		}

		//удаляем задачу
		sma.DelTaskFiltration(clientID, taskID)

		return
	}

	//создаем директорию для хранения отфильтрованных файлов
	if err := createDirectoryForFiltering(sma, clientID, taskID, rootDirStoringFiles); err != nil {
		saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
			Description: fmt.Sprint(err),
			FuncName:    fn,
		})

		d := "источник сообщает - ошибка при создании директории для хранения отфильтрованных файлов"
		if err := np.SendMsgNotify("danger", "filtration control", d, "stop"); err != nil {
			saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
				Description: fmt.Sprint(err),
				FuncName:    fn,
			})
		}

		//отправляем ответ на снятие задачи
		if err := sendMsgTypeFilteringRefused(cwtResText, clientID, taskID); err != nil {
			saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
				Description: fmt.Sprint(err),
				FuncName:    fn,
			})
		}

		//удаляем задачу
		sma.DelTaskFiltration(clientID, taskID)

		return
	}

	//создаем файл README с описанием параметров фильтрации
	if err := createFileReadme(sma, clientID, taskID); err != nil {
		saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
			Description: fmt.Sprint(err),
			FuncName:    fn,
		})

		d := "источник сообщает - невозможно создать файл с информацией о параметрах фильтрации"
		if err := np.SendMsgNotify("danger", "filtration control", d, "stop"); err != nil {
			saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
				Description: fmt.Sprint(err),
				FuncName:    fn,
			})
		}

		//отправляем ответ на снятие задачи
		if err := sendMsgTypeFilteringRefused(cwtResText, clientID, taskID); err != nil {
			saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
				Description: fmt.Sprint(err),
				FuncName:    fn,
			})
		}

		//удаляем задачу
		sma.DelTaskFiltration(clientID, taskID)

		return
	}

	as := sma.GetApplicationSetting()

	//формируем шаблон фильтрации
	//patternScript := createPatternScript(info, as.TypeAreaNetwork)
	bpfPattern := createBPFPattern(info, as.TypeAreaNetwork)

	/* ===--- This is temporary ---=== */
	saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
		TypeMessage: "info",
		Description: fmt.Sprintf("Pattern filtration script: %s\n", bpfPattern),
		FuncName:    fn,
	})

	//изменяем статус задачи
	_ = sma.SetInfoTaskFiltration(clientID, taskID, map[string]interface{}{"Status": "execute"})

	done := make(chan chanDone, len(info.ListFiles))

	for dirName := range info.ListFiles {
		if len(info.ListFiles[dirName]) == 0 {
			continue
		}

		newChanStop := make(chan struct{})

		if err := sma.AddNewChanStopProcessionFiltrationTask(clientID, taskID, newChanStop); err != nil {
			saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
				Description: fmt.Sprint(err),
				FuncName:    fn,
			})
		}

		//запуск фильтрации для каждой директории
		go performingFilter(done, info, sma, np, dirName, bpfPattern, saveMessageApp, newChanStop)

		//go executeFiltration(done, info, sma, np, dirName, bpfPattern, saveMessageApp, newChanStop)
	}

	saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
		TypeMessage: "info",
		Description: fmt.Sprintf("start of a task to filter with the ID %v", taskID),
		FuncName:    fn,
	})

	//обработка информации о завершении фильтрации для каждой директории
	filteringComplete(sma, np, saveMessageApp, done)
}

//networkTrafficFileSettingsType
// filePathIn - директория в которой находится файл подлежащий декодированию
// fileNameIn - имя файла подлежащего декодированию
// filePathOut - директория в которою сохраняются результаты декодированию
// fileNameOut - имя файла в который сохраняются результаты дикодирования
type networkTrafficFileSettingsType struct {
	filePathIn  string
	fileNameIn  string
	filePathOut string
	fileNameOut string
}

//performingFilter обеспечивает контроль за ходом выполнения фильтрации
func performingFilter(
	done chan<- chanDone,
	ft *configure.FiltrationTasks,
	sma *configure.StoreMemoryApplication,
	np common.NotifyParameters,
	dirName string,
	bpfPattern string,
	saveMessageApp *savemessageapp.PathDirLocationLogFiles,
	chanStop <-chan struct{}) {

	fn := "performingFilter"

	/* ===--- This is temporary ---=== */
	saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
		TypeMessage: "info",
		Description: fmt.Sprintf("START filtration for directory: %s\n", dirName),
		FuncName:    fn,
	})

DONE:
	for _, file := range ft.ListFiles[dirName] {
		select {
		//выполнится если в канал придет запрос на останов фильтрации
		case <-chanStop:
			break DONE

		default:
			var successfulFiltering bool

			if err := networkTrafficFilter(networkTrafficFileSettingsType{
				filePathIn:  dirName,
				fileNameIn:  file,
				filePathOut: ft.FileStorageDirectory,
				fileNameOut: file,
			}, bpfPattern); err != nil {

				fmt.Printf("func '%v', ERROR: '%v'\n", fn, err)

				//если ошибка увеличиваем количество обработанных с ошибкой файлов
				if _, err := sma.IncrementNumNotFoundIndexFiles(np.ClientID, np.TaskID); err != nil {
					saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
						Description: fmt.Sprint(err),
						FuncName:    fn,
					})
				}
			}

			fmt.Printf("func '%v', filtering file '%s' is complete\n", fn, file)

			//увеличиваем кол-во обработанных файлов
			if _, err := sma.IncrementNumProcessedFiles(np.ClientID, np.TaskID); err != nil {
				saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
					Description: fmt.Sprintf("%v\t%v, file: %v", err, dirName, file),
					FuncName:    fn,
				})
			}

			pathToFile := path.Join(ft.FileStorageDirectory, file)

			fileSize, fileHex, err := getFileParameters(pathToFile)
			if err != nil {
				saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
					Description: fmt.Sprint(err),
					FuncName:    fn,
				})
			}

			//если файл имеет размер больше 24 байта прибавляем его к найденным и складываем общий размер найденных файлов
			if fileSize > int64(24) {
				successfulFiltering = true

				if _, err := sma.IncrementNumFoundFiles(np.ClientID, np.TaskID, fileSize); err != nil {
					saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
						Description: fmt.Sprint(err),
						FuncName:    fn,
					})
				}
			} else {
				if err := os.Remove(pathToFile); err != nil {
					saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
						Description: fmt.Sprint(err),
						FuncName:    fn,
					})
				}
			}

			taskInfo, err := sma.GetInfoTaskFiltration(np.ClientID, np.TaskID)
			if err != nil {
				saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
					Description: fmt.Sprint(err),
					FuncName:    fn,
				})

				break DONE
			}

			msgRes := configure.MsgTypeFiltration{
				MsgType: "filtration",
				Info: configure.DetailInfoMsgFiltration{
					TaskID:                          np.TaskID,
					TaskStatus:                      "execute",
					NumberFilesMeetFilterParameters: taskInfo.NumberFilesMeetFilterParameters,
					NumberProcessedFiles:            taskInfo.NumberProcessedFiles,
					NumberFilesFoundResultFiltering: taskInfo.NumberFilesFoundResultFiltering,
					NumberDirectoryFiltartion:       len(taskInfo.ListFiles),
					NumberErrorProcessedFiles:       taskInfo.NumberErrorProcessedFiles,
					SizeFilesMeetFilterParameters:   taskInfo.SizeFilesMeetFilterParameters,
					SizeFilesFoundResultFiltering:   taskInfo.SizeFilesFoundResultFiltering,
					PathStorageSource:               taskInfo.FileStorageDirectory,
					FoundFilesInformation:           map[string]*configure.InputFilesInformation{},
				},
			}

			if successfulFiltering {
				msgRes.Info.FoundFilesInformation[file] = &configure.InputFilesInformation{
					Size: fileSize,
					Hex:  fileHex,
				}
			}

			fmt.Printf("func '%s', send JSON message: '%v' to client\n", fn, msgRes)

			resJSON, err := json.Marshal(msgRes)
			if err != nil {

				fmt.Printf("func '%s', ERROR: '%v'\n", fn, err)

				saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
					Description: fmt.Sprint(err),
					FuncName:    fn,
				})

				break DONE
			}

			fmt.Printf("func '%s', send JSON message ---->\n", fn)

			//сообщение о ходе процесса фильтрации
			np.ChanRes <- configure.MsgWsTransmission{
				ClientID: np.ClientID,
				Data:     &resJSON,
			}
		}
	}

	sendInChan := chanDone{
		ClientID:       np.ClientID,
		TaskID:         np.TaskID,
		DirectoryName:  dirName,
		TypeProcessing: "complete",
	}

	ti, err := sma.GetInfoTaskFiltration(np.ClientID, np.TaskID)
	if err != nil {
		saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
			Description: fmt.Sprint(err),
			FuncName:    fn,
		})
		done <- sendInChan

		return
	}

	sendInChan.TypeProcessing = ti.Status
	done <- sendInChan

	fmt.Printf("func '%s', ======= END ======\n", fn)
}

//networkTrafficFilter выполняет непосредственную фильтрация каждого файла
func networkTrafficFilter(ntfs networkTrafficFileSettingsType, pattern string) error {
	var (
		handle *pcap.Handle
		wf     *os.File
		nwf    *pcapgo.Writer
		err    error
	)

	fmt.Println("func 'networkTrafficFilter', START...")

	handle, err = pcap.OpenOffline(path.Join(ntfs.filePathIn, ntfs.fileNameIn))
	if err != nil {
		return err
	}
	defer handle.Close()

	err = handle.SetBPFFilter(pattern)
	if err != nil {
		return err
	}

	wf, err = os.OpenFile(path.Join(ntfs.filePathOut, ntfs.fileNameOut), os.O_RDWR|os.O_CREATE|os.O_APPEND, 0666)
	if err != nil {
		return err
	}
	defer wf.Close()

	nwf = pcapgo.NewWriter(wf)
	if err := nwf.WriteFileHeader(1600, layers.LinkTypeEthernet); err != nil {
		return err
	}

	packetSource := gopacket.NewPacketSource(handle, handle.LinkType())
	for packet := range packetSource.Packets() {
		if err := nwf.WritePacket(gopacket.CaptureInfo{
			Timestamp:      packet.Metadata().Timestamp,
			CaptureLength:  packet.Metadata().CaptureLength,
			Length:         packet.Metadata().Length,
			InterfaceIndex: packet.Metadata().InterfaceIndex,
			AncillaryData:  packet.Metadata().AncillaryData,
		}, packet.Data()); err != nil {
			break
		}
	}

	fmt.Println("func 'networkTrafficFilter', END...")

	return err
}

//выполнение фильтрации
/*func executeFiltration(
	done chan<- chanDone,
	ft *configure.FiltrationTasks,
	sma *configure.StoreMemoryApplication,
	np common.NotifyParameters,
	dirName, ps string,
	saveMessageApp *savemessageapp.PathDirLocationLogFiles,
	chanStop <-chan struct{}) {

	fn := "executeFiltration"

DONE:
	for _, file := range ft.ListFiles[dirName] {
		patternScript := ps

		select {
		//выполнится если в канал придет запрос на останов фильтрации
		case <-chanStop:
			break DONE

		default:
			var successfulFiltering bool

			//заменяем путь и имя до фильтруемого файла
			patternScript = strings.Replace(patternScript, "$path_file_name", path.Join(dirName, file), -1)
			//заменяем имя файла в который будет сохранятся результат фильтрации
			patternScript = strings.Replace(patternScript, "$file_name_result", file, -1)

			//запускаем сформированный скрипт для поиска файлов
			if err := exec.Command("sh", "-c", patternScript).Run(); err != nil {
				saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
					Description: fmt.Sprintf("%v\t%v, file: %v", err, dirName, file),
					FuncName:    fn,
				})

				//если ошибка увеличиваем количество обработанных с ошибкой файлов
				if _, err := sma.IncrementNumNotFoundIndexFiles(np.ClientID, np.TaskID); err != nil {
					saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
						Description: fmt.Sprint(err),
						FuncName:    fn,
					})
				}
			}

			//увеличиваем кол-во обработанных файлов
			if _, err := sma.IncrementNumProcessedFiles(np.ClientID, np.TaskID); err != nil {
				saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
					Description: fmt.Sprintf("%v\t%v, file: %v", err, dirName, file),
					FuncName:    fn,
				})
			}

			pathToFile := path.Join(ft.FileStorageDirectory, file)

			fileSize, fileHex, err := getFileParameters(pathToFile)
			if err != nil {
				saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
					Description: fmt.Sprint(err),
					FuncName:    fn,
				})
			}

			//если файл имеет размер больше 24 байта прибавляем его к найденным и складываем общий размер найденных файлов
			if fileSize > int64(24) {
				successfulFiltering = true

				if _, err := sma.IncrementNumFoundFiles(np.ClientID, np.TaskID, fileSize); err != nil {
					saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
						Description: fmt.Sprint(err),
						FuncName:    fn,
					})
				}
			} else {
				if err := os.Remove(pathToFile); err != nil {
					saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
						Description: fmt.Sprint(err),
						FuncName:    fn,
					})
				}
			}

			taskInfo, err := sma.GetInfoTaskFiltration(np.ClientID, np.TaskID)
			if err != nil {
				saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
					Description: fmt.Sprint(err),
					FuncName:    fn,
				})

				break DONE
			}

			msgRes := configure.MsgTypeFiltration{
				MsgType: "filtration",
				Info: configure.DetailInfoMsgFiltration{
					TaskID:                          np.TaskID,
					TaskStatus:                      "execute",
					NumberFilesMeetFilterParameters: taskInfo.NumberFilesMeetFilterParameters,
					NumberProcessedFiles:            taskInfo.NumberProcessedFiles,
					NumberFilesFoundResultFiltering: taskInfo.NumberFilesFoundResultFiltering,
					NumberDirectoryFiltartion:       len(taskInfo.ListFiles),
					NumberErrorProcessedFiles:       taskInfo.NumberErrorProcessedFiles,
					SizeFilesMeetFilterParameters:   taskInfo.SizeFilesMeetFilterParameters,
					SizeFilesFoundResultFiltering:   taskInfo.SizeFilesFoundResultFiltering,
					PathStorageSource:               taskInfo.FileStorageDirectory,
					FoundFilesInformation:           map[string]*configure.InputFilesInformation{},
				},
			}

			if successfulFiltering {
				msgRes.Info.FoundFilesInformation[file] = &configure.InputFilesInformation{
					Size: fileSize,
					Hex:  fileHex,
				}
			}

			resJSON, err := json.Marshal(msgRes)
			if err != nil {
				saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
					Description: fmt.Sprint(err),
					FuncName:    fn,
				})

				break DONE
			}

			//сообщение о ходе процесса фильтрации
			np.ChanRes <- configure.MsgWsTransmission{
				ClientID: np.ClientID,
				Data:     &resJSON,
			}
		}
	}

	sendInChan := chanDone{
		ClientID:       np.ClientID,
		TaskID:         np.TaskID,
		DirectoryName:  dirName,
		TypeProcessing: "complete",
	}

	ti, err := sma.GetInfoTaskFiltration(np.ClientID, np.TaskID)
	if err != nil {
		saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
			Description: fmt.Sprint(err),
			FuncName:    fn,
		})
		done <- sendInChan

		return
	}

	sendInChan.TypeProcessing = ti.Status
	done <- sendInChan
}*/

//завершение выполнения фильтрации
func filteringComplete(
	sma *configure.StoreMemoryApplication,
	np common.NotifyParameters,
	saveMessageApp *savemessageapp.PathDirLocationLogFiles,
	done chan chanDone) {

	defer close(done)

	var dirComplete int
	var responseDone chanDone
	fn := "filteringComplete"

	taskInfo, err := sma.GetInfoTaskFiltration(np.ClientID, np.TaskID)
	if err != nil {
		saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
			Description: fmt.Sprint(err),
			FuncName:    fn,
		})

		return
	}

	num := len(taskInfo.ListFiles)

	for dirComplete < num {
		responseDone = <-done

		fmt.Printf("func 'filteringComplete', dir complete --- %d ---||||\n", dirComplete)

		if np.TaskID == responseDone.TaskID {
			dirComplete++
		}
	}

	tp := responseDone.TypeProcessing
	if tp == "execute" {
		tp = "complete"
	}

	if err := sma.SetInfoTaskFiltration(np.ClientID, np.TaskID, map[string]interface{}{"Status": tp}); err != nil {
		saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
			Description: fmt.Sprint(err),
			FuncName:    fn,
		})
	}

	//отправляем сообщение о завершении фильтрации и передаем СПИСОК ВСЕХ найденных в результате фильтрации файлов
	if err := SendMessageFiltrationComplete(np.ChanRes, sma, np.ClientID, np.TaskID); err != nil {
		saveMessageApp.LogMessage(savemessageapp.TypeLogMessage{
			Description: fmt.Sprint(err),
			FuncName:    fn,
		})
	}

	fmt.Printf("func 'filteringComplete', Task status is: '%s'\n", tp)
}
