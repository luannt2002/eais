package validation

import (
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
	"strings"
	"testing"
)

func bareEngine(t *testing.T) *normalization.Engine {
	t.Helper()
	e, err := normalization.Compile(normalization.Lexicon{})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func massEngine(t *testing.T) *normalization.Engine {
	t.Helper()
	e, err := normalization.Compile(normalization.Lexicon{Units: []normalization.UnitDef{
		{Unit: "kg", Kind: "quantity", Dimension: "mass", ToBase: "1", Aliases: []string{"kg"}},
		{Unit: "g", Kind: "quantity", Dimension: "mass", ToBase: "0.001", Aliases: []string{"g", "gam"}},
		{Unit: "%", Kind: "quantity", Dimension: "ratio", ToBase: "1", Aliases: []string{"%"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

type loaiSoCa struct {
	ten, hoi, doan, nhap, ref string
	mass                      bool
}

func (c loaiSoCa) chay(t *testing.T) ([]contracts.Violation, []NumberKind, []contracts.Violation) {
	t.Helper()
	e := bareEngine(t)
	if c.mass {
		e = massEngine(t)
	}
	q := e.Normalize(c.hoi, normalization.Options{Now: now})
	var skip [][2]int
	if c.ref != "" {
		i := strings.Index(q.Raw, c.ref)
		skip = [][2]int{{i, i + len(c.ref)}}
	}
	ev := passage(e, c.doan)
	got, kinds := TypedFidelity(e, contracts.Draft{Text: c.nhap}, ev, AskedNumbers(q, skip), now)
	return got, kinds, Fidelity(e, contracts.Draft{Text: c.nhap}, ev, nil, now)
}

func kindsOf(ks []NumberKind) string {
	var out []string
	for _, k := range ks {
		out = append(out, k.Raw+":"+k.Kind)
	}
	return strings.Join(out, " | ")
}

const bangSTT = "| STT | Thành phần | Mã | % |\n|---|---|---|---|\n| 1 | Chất A | ab1234 | 87 |\n| 2 | Chất B | cd5678 | 0.6 |"

const bangPhanTram = "| Thành phần | % |\n|---|---|\n| Thành phần A | 70 |\n| Thành phần B | 20 |\n| Thành phần C | 10 |"

func TestNumberKindsPositive(t *testing.T) {
	for _, c := range []struct {
		loaiSoCa
		kinds string
	}{
		{loaiSoCa{ten: "số người hỏi đưa, câu hỏi vì sao",
			hoi:  "Ngưỡng tận 47 độ mà phòng mình tầm 30 độ sao vẫn đạt được vậy? lần đổi trước có tăng phụ trợ lên rồi đúng ko",
			doan: "Ngưỡng tối thiểu của mẫu là 47 độ.",
			nhap: "Phòng ở tầm 30 độ, thấp hơn ngưỡng 47 độ nên cần phụ trợ."}, "30:người hỏi đưa"},
		{loaiSoCa{ten: "số dính chữ đơn vị + phép tính",
			hoi:  "pha 500g mẫu ban đầu thì cân bao nhiêu g chất A với chất B",
			doan: "Chất A chiếm 20 %, chất B chiếm 5 %.",
			nhap: "Pha 500 g mẫu: chất A 500 g × 20 % = 100 g, chất B 500 g × 5 % = 25 g."},
			"500:người hỏi đưa | 500:người hỏi đưa | 100:tính ra | 500:người hỏi đưa | 25:tính ra"},
		{loaiSoCa{ten: "số người hỏi đưa kèm chữ đơn vị",
			hoi:  "mẫu đo 60 độ ra 83 đơn vị thì nên đo thêm góc nào theo tiêu chuẩn",
			doan: "Góc 60 độ vượt 70 đơn vị thì đo thêm góc 20 độ.",
			nhap: "Mẫu đo 60 độ được 83 đơn vị, vượt 70 đơn vị nên đo thêm góc 20 độ."}, "83:người hỏi đưa"},
		{loaiSoCa{ten: "cộng cột bảng",
			hoi: "bảng 3.3 mẫu lần 2 cộng lại có đủ 100% không, cộng giùm e", ref: "3.3",
			doan: bangPhanTram,
			nhap: "A 70 %, B 20 %, C 10 %; cộng lại 70 + 20 + 10 = 100 %."}, "100:tính ra"},
		{loaiSoCa{ten: "phép tính đổi đơn vị (pack khai kg, g)", mass: true,
			hoi:  "mẻ 2 kg mẫu B ban đầu thì chất C với chất D cân bao nhiêu gam",
			doan: "Chất C chiếm 2 %, chất D chiếm 1,5 %.",
			nhap: "Mẻ 2 kg: chất C 2 kg × 2 % = 40 g, chất D 2 kg × 1,5 % = 30 g."},
			"2 kg:người hỏi đưa | 2 kg:người hỏi đưa | 40 g:tính ra | 2 kg:người hỏi đưa | 30 g:tính ra"},
		{loaiSoCa{ten: "pack không khai đơn vị: phép tính giữ đơn vị",
			hoi:  "mẻ 2 kg mẫu B ban đầu thì chất C với chất D cân bao nhiêu gam",
			doan: "Chất C chiếm 2 %, chất D chiếm 1,5 %.",
			nhap: "Mẻ 2 kg: chất C 2 kg × 2 % = 0,04 kg."}, "0,04:tính ra"},
		{loaiSoCa{ten: "ô bảng không chữ đơn vị (đơn vị ở tiêu đề cột)",
			hoi:  "pha 500g mẫu ban đầu thì cân bao nhiêu g chất A với chất B",
			doan: bangSTT, nhap: "Chất A: 500 g × 87 % = 435 g; chất B: 500 g × 0,6 % = 3 g."},
			"500:người hỏi đưa | 435:tính ra | 500:người hỏi đưa | 3:tính ra"},
		{loaiSoCa{ten: "nhắc lại cả phần sau của cụm câu hỏi",
			hoi:  "Ngưỡng tận 47 độ mà phòng mình tầm 30 độ sao vẫn đạt được vậy?",
			doan: "Ngưỡng tối thiểu của mẫu là 47 độ.",
			nhap: "Phòng mình tầm 30 độ vẫn đạt được vì có phụ trợ."}, "30:người hỏi đưa"},
		{loaiSoCa{ten: "làm tròn khi viết ≈",
			hoi:  "chia đều thì mỗi phần bao nhiêu",
			doan: "Các số 10 và 3.",
			nhap: "Mỗi nhóm 10 / 3 ≈ 3,33."}, "3,33:tính ra"},
	} {
		t.Run(c.ten, func(t *testing.T) {
			got, kinds, cu := c.chay(t)
			if len(got) != 0 || kindsOf(kinds) != c.kinds {
				t.Errorf("bật loại số: muốn 0 vi phạm, loại %q; được %+v, loại %q", c.kinds, got, kindsOf(kinds))
			}
			if len(cu) == 0 {
				t.Errorf("tắt loại số (Fidelity như cũ): ca này phải vẫn bị chặn như ngày 03/11")
			}
		})
	}
}

func TestNumberKindsNegative(t *testing.T) {
	const hoiPhong = "Ngưỡng tận 47 độ mà phòng mình tầm 30 độ sao vẫn đạt được vậy?"
	const hoiMe = "mẻ 2 kg mẫu B ban đầu thì chất C cân bao nhiêu gam"
	const nghiPhep = "Gửi đơn trước 5 ngày làm việc."
	const nghiPhep2 = "Nghỉ phép: xin phép 5 ngày làm việc trước khi nghỉ."
	const hoiNguong, doanNguong = "Theo quy trình, phòng mình tầm 30 độ thì ngưỡng tối thiểu là bao nhiêu?", "Ngưỡng tối thiểu của mẫu là 47 độ."
	for _, c := range []struct {
		loaiSoCa
		vp []string
	}{

		{loaiSoCa{ten: "100 nghìn tỷ khi bằng chứng chỉ có 100 nghìn", hoi: "Doanh thu quý 3 đạt 100 nghìn thì lãi bao nhiêu?",
			doan: "Doanh thu quý 3 đạt 100 nghìn đồng; chi phí 1,2 nghìn đồng; lãi 50 ngàn đồng.", nhap: "Doanh thu quý 3 đạt 100 nghìn tỷ đồng."},
			[]string{"100 nghìn tỷ"}},
		{loaiSoCa{ten: "1 Tỷ bịa không lọt nhờ tỷ lệ 15 %", hoi: "Tỷ lệ 15% thì vốn bao nhiêu?", doan: "Tỷ lệ 15%.", nhap: "Vốn 1 Tỷ."},
			[]string{"1 Tỷ"}},

		{loaiSoCa{ten: "khác giá trị", hoi: hoiPhong, doan: "Ngưỡng tối thiểu là 47 độ.", nhap: "Phòng ở tầm 31 độ."}, []string{"31"}},
		{loaiSoCa{ten: "khác đơn vị", hoi: hoiPhong, doan: "Ngưỡng tối thiểu là 47 độ.", nhap: "Sấy 30 phút."}, []string{"30"}},
		{loaiSoCa{ten: "mất đơn vị", hoi: hoiPhong, doan: "Ngưỡng tối thiểu là 47 độ.", nhap: "Nhiệt độ phòng là 30."}, []string{"30"}},
		{loaiSoCa{ten: "khác đơn vị S2", mass: true, hoi: hoiMe, doan: "Chất C chiếm 2 %.", nhap: "Cần 2 g chất C."}, []string{"2 g"}},

		{loaiSoCa{ten: "đúng cụm, khác đơn vị", hoi: hoiPhong, doan: "Ngưỡng tối thiểu là 47 độ.", nhap: "Phòng mình tầm 30 phút."}, []string{"30"}},
		{loaiSoCa{ten: "đúng cụm, mất đơn vị", hoi: hoiPhong, doan: "Ngưỡng tối thiểu là 47 độ.", nhap: "Phòng mình tầm 30."}, []string{"30"}},
		{loaiSoCa{ten: "đúng cụm, khác đơn vị S2", mass: true, hoi: hoiMe, doan: "Chất C chiếm 2 %.", nhap: "Mẻ 2 g."}, []string{"2 g"}},
		{loaiSoCa{ten: "toán hạng từ câu hỏi khác đơn vị", hoi: "pha 500g mẫu thì cân bao nhiêu g chất A", doan: "Chất A chiếm 20 %.",
			nhap: "Chất A: 500 kg × 20 % = 100 kg."}, []string{"500", "100"}},

		{loaiSoCa{ten: "xác nhận số sai", hoi: "Nghỉ phép phải báo trước 30 ngày làm việc đúng không?", doan: "Gửi đơn trước 5 ngày làm việc.",
			nhap: "Đúng, phải báo trước 30 ngày làm việc."}, []string{"30"}},
		{loaiSoCa{ten: "xác nhận qua đuôi hỏi sau dấu phẩy", hoi: "Nghỉ phép báo trước 30 ngày làm việc, phải ko?", doan: "Gửi đơn trước 5 ngày làm việc.",
			nhap: "Phải, báo trước 30 ngày làm việc."}, []string{"30"}},
		{loaiSoCa{ten: "có đủ … không mà không cộng", hoi: "bảng 3.3 mẫu lần 2 cộng lại có đủ 100% không, cộng giùm e", ref: "3.3",
			doan: "| Thành phần A | 70 |\n| Thành phần B | 20 |\n| Thành phần C | 5 |", nhap: "Có, đủ 100 %."}, []string{"100"}},

		{loaiSoCa{ten: "kết quả sai", mass: true, hoi: hoiMe, doan: "Chất C chiếm 2 %.", nhap: "Chất C: 2 kg × 2 % = 50 g."},
			[]string{"2 kg", "50 g"}},
		{loaiSoCa{ten: "kết quả sai, pack không đơn vị", hoi: "pha 500g mẫu thì cân bao nhiêu", doan: "Chất A chiếm 20 %.",
			nhap: "Chất A: 500 g × 20 % = 120 g."}, []string{"500", "120"}},
		{loaiSoCa{ten: "cộng sai", hoi: "cộng lại có đủ không", doan: strings.Replace(bangPhanTram, "| 10 |", "| 5 |", 1), nhap: "70 + 20 + 5 = 100 %."},
			[]string{"100"}},
		{loaiSoCa{ten: "toán hạng không nguồn", mass: true, hoi: hoiMe, doan: "Chất C chiếm 2 %.", nhap: "Chất C: 3 kg × 2 % = 60 g."},
			[]string{"3 kg", "60 g"}},
		{loaiSoCa{ten: "đổi đơn vị pack không khai", hoi: hoiMe, doan: "Chất C chiếm 2 %.", nhap: "Chất C: 2 kg × 2 % = 40 g."}, []string{"40"}},
		{loaiSoCa{ten: "trộn nhóm dấu", hoi: "tính giùm", doan: "Các số 2, 3 và 4.", nhap: "2 + 3 × 4 = 14."}, []string{"14"}},
		{loaiSoCa{ten: "phép tính không trọn", hoi: "tính giùm", doan: "Các số 2, 3 và 4.", nhap: "(2 + 3) × 4 = 20."}, []string{"20"}},
		{loaiSoCa{ten: "làm tròn quá nửa đơn vị", hoi: "chia đều", doan: "Tổng 10 phần, chia 3 nhóm.", nhap: "10 / 3 ≈ 3,4."}, []string{"3,4"}},
		{loaiSoCa{ten: "nhân số trần ra đơn vị bịa", hoi: "tính giùm", doan: "Các số 2, 3 và 4.", nhap: "2 × 3 = 6 kg."}, []string{"6"}},

		{loaiSoCa{ten: "bảng 3.3 dùng như lượng", hoi: "bảng 3.3 mẫu lần 2 gồm những gì", ref: "3.3", doan: "| Thành phần A | 70 |",
			nhap: "Dùng 3.3 kg thành phần A."}, []string{"3.3"}},
		{loaiSoCa{ten: "số hiệu bảng đọc thành giá trị", hoi: "Theo bảng 2.4, mẫu A khô bao lâu?", ref: "2.4", doan: "| Khô bề mặt (phút) | 15 |",
			nhap: "Theo bảng 2.4, mẫu A khô sau 2.4."}, []string{"2.4", "2.4"}},

		{loaiSoCa{ten: "có / không: đúng không ạ", hoi: "Theo quy trình, nghỉ phép phải báo trước 30 ngày làm việc đúng không ạ?", doan: nghiPhep,
			nhap: "Đúng, phải báo trước 30 ngày làm việc."}, []string{"30"}},
		{loaiSoCa{ten: "có / không: đuôi hỏi thành câu riêng", hoi: "Nghỉ phép phải báo trước 30 ngày làm việc. Đúng không?", doan: nghiPhep,
			nhap: "Đúng, phải báo trước 30 ngày làm việc."}, []string{"30"}},
		{loaiSoCa{ten: "có / không: à", hoi: "Nghỉ phép phải báo trước 30 ngày làm việc à?", doan: nghiPhep,
			nhap: "Đúng, phải báo trước 30 ngày làm việc."}, []string{"30"}},
		{loaiSoCa{ten: "có / không: có phải", hoi: "Có phải nghỉ phép báo trước 30 ngày làm việc?", doan: nghiPhep,
			nhap: "Phải, báo trước 30 ngày làm việc."}, []string{"30"}},
		{loaiSoCa{ten: "có / không: đúng hok", hoi: "nghỉ phép báo trước 30 ngày làm việc đúng hok", doan: nghiPhep,
			nhap: "Đúng, báo trước 30 ngày làm việc."}, []string{"30"}},
		{loaiSoCa{ten: "có / không: phải không anh", hoi: "Nghỉ phép báo trước 30 ngày làm việc phải không anh?", doan: nghiPhep,
			nhap: "Phải, báo trước 30 ngày làm việc."}, []string{"30"}},

		{loaiSoCa{ten: "tiền đề trái bằng chứng", hoi: "Nghỉ phép báo trước 30 ngày làm việc thì nghỉ ốm báo trước bao lâu?", doan: nghiPhep,
			nhap: "Nghỉ phép báo trước 30 ngày làm việc."}, []string{"30"}},

		{loaiSoCa{ten: "gán cho đại lượng được hỏi", hoi: hoiNguong, doan: doanNguong, nhap: "Ngưỡng tối thiểu là 30 độ."}, []string{"30"}},
		{loaiSoCa{ten: "gán cho đại lượng được hỏi, mượn từ của câu hỏi", hoi: hoiNguong, doan: doanNguong, nhap: "Ngưỡng tối thiểu tầm 30 độ."},
			[]string{"30"}},
		{loaiSoCa{ten: "gán qua dấu hai chấm", hoi: hoiNguong, doan: doanNguong, nhap: "Ngưỡng tối thiểu: 30 độ."}, []string{"30"}},
		{loaiSoCa{ten: "gán qua vế sau thì", hoi: hoiNguong, doan: doanNguong, nhap: "Ngưỡng tối thiểu thì tầm 30 độ."}, []string{"30"}},
		{loaiSoCa{ten: "có từ đầu cụm nhưng thêm chủ thể khác", hoi: hoiNguong, doan: doanNguong, nhap: "Ngưỡng tối thiểu phòng mình tầm 30 độ."},
			[]string{"30"}},
		{loaiSoCa{ten: "gán qua vế sau dấu phẩy", hoi: hoiNguong, doan: doanNguong, nhap: "Ngưỡng tối thiểu, tầm 30 độ."}, []string{"30"}},
		{loaiSoCa{ten: "câu hỏi lựa chọn", hoi: "Nghỉ phép báo trước 30 ngày làm việc hay bao nhiêu ngày?", doan: "Nghỉ phép: xin phép 5 ngày làm việc trước khi nghỉ.",
			nhap: "Đúng, báo trước 30 ngày làm việc."}, []string{"30"}},
		{loaiSoCa{ten: "lần nhắc đúng cụm qua, lần gán sai cụm chặn", hoi: hoiNguong, doan: doanNguong,
			nhap: "Phòng mình tầm 30 độ thì ngưỡng tối thiểu là 30 độ."}, []string{"30"}},
		{loaiSoCa{ten: "vế không có từ nội dung nào (đóng khi lỗi)", hoi: "pha 500g mẫu thì cân bao nhiêu g chất A", doan: "Chất A chiếm 20 %.",
			nhap: "Với 500 g mẫu, cân thêm chất A."}, []string{"500"}},

		{loaiSoCa{ten: "toán hạng mượn số trần khác đơn vị", hoi: "Theo quy trình, giá bao nhiêu?", doan: "Bảo hành 12 tháng, chiết khấu 5 %.",
			nhap: "Giá 12 kg × 5 % = 0,6 kg."}, []string{"0,6"}},
		{loaiSoCa{ten: "ô bảng không chữ đơn vị không nuôi đơn vị vật lý", hoi: "Theo quy trình, giá bao nhiêu?",
			doan: "| Bảo hành (tháng) | 12 |\n| Chiết khấu | 5 % |", nhap: "Giá 12 kg × 5 % = 0,6 kg."}, []string{"0,6"}},
		{loaiSoCa{ten: "toán hạng trần, bằng chứng có chữ đơn vị", hoi: "chia đều thì mỗi phần bao nhiêu", doan: "Tổng 10 phần, chia 3 nhóm.",
			nhap: "Mỗi nhóm 10 / 3 ≈ 3,33."}, []string{"3,33"}},

		{loaiSoCa{ten: "= ra 0 khi tính ra khác 0", mass: true, hoi: hoiMe, doan: "Chất C chiếm 2 %.", nhap: "Chất C: 2 kg × 2 % = 0 kg."},
			[]string{"2 kg", "0 kg"}},
		{loaiSoCa{ten: "≈ 0 khi tính ra khác 0", mass: true, hoi: hoiMe, doan: "Chất C chiếm 2 %.", nhap: "Chất C: 2 kg × 2 % ≈ 0 kg."},
			[]string{"2 kg", "0 kg"}},
		{loaiSoCa{ten: "= làm tròn lên", hoi: "tính giùm", doan: "Các số 1,5 và 1.", nhap: "1,5 × 1 = 2."}, []string{"2"}},
		{loaiSoCa{ten: "= làm tròn thập phân", hoi: "chia đều", doan: "Các số 10 và 3.", nhap: "10 / 3 = 3,33."}, []string{"3,33"}},

		{loaiSoCa{ten: "chuỗi bằng", mass: true, hoi: "mẻ 2 kg thì chất C cân bao nhiêu gam", doan: "Chất C chiếm 2 %.",
			nhap: "Chất C: 2 kg × 2 % = 0,04 kg = 40 g."}, []string{"40 g"}},
		{loaiSoCa{ten: "nhắc lại kết quả", hoi: "cộng lại có đủ không", doan: bangPhanTram,
			nhap: "70 + 20 + 10 = 100 %, đủ 100 %."}, []string{"100"}},
		{loaiSoCa{ten: "a = b đổi đơn vị số người hỏi", mass: true, hoi: hoiMe, doan: "Chất C chiếm 2 %.", nhap: "Mẻ 2 kg = 2000 g."},
			[]string{"2 kg", "2000 g"}},

		{loaiSoCa{ten: "có / không: chứ gì", hoi: "Nghỉ phép phải báo trước 30 ngày làm việc chứ gì?", doan: nghiPhep2,
			nhap: "Đúng, nghỉ phép báo trước 30 ngày làm việc."}, []string{"30"}},
		{loaiSoCa{ten: "có / không: , đúng không nào", hoi: "Nghỉ phép phải báo trước 30 ngày làm việc, đúng không nào?", doan: nghiPhep2,
			nhap: "Đúng, nghỉ phép báo trước 30 ngày làm việc."}, []string{"30"}},
		{loaiSoCa{ten: "có / không: phải không nào", hoi: "Nghỉ phép phải báo trước 30 ngày làm việc phải không nào?", doan: nghiPhep2,
			nhap: "Đúng, nghỉ phép báo trước 30 ngày làm việc."}, []string{"30"}},
		{loaiSoCa{ten: "có / không giữa vế rồi hỏi nội dung", hoi: "Nghỉ phép báo trước 30 ngày đúng không thì nghỉ ốm báo trước bao lâu?",
			doan: nghiPhep2, nhap: "Đúng, nghỉ phép báo trước 30 ngày làm việc."}, []string{"30"}},
		{loaiSoCa{ten: "có / không: ko giữa vế", hoi: "Nghỉ phép báo trước 30 ngày đúng ko còn nghỉ ốm thì bao lâu?", doan: nghiPhep2,
			nhap: "Đúng, nghỉ phép báo trước 30 ngày."}, []string{"30"}},
		{loaiSoCa{ten: "có / không: à rồi hỏi nội dung", hoi: "Nghỉ phép báo trước 30 ngày à, vậy nghỉ ốm báo trước bao lâu?", doan: nghiPhep2,
			nhap: "Đúng, nghỉ phép báo trước 30 ngày."}, []string{"30"}},
		{loaiSoCa{ten: "hỏi lại: sao cuối câu", hoi: "Nghỉ phép báo trước 30 ngày sao?", doan: nghiPhep2,
			nhap: "Đúng, nghỉ phép báo trước 30 ngày."}, []string{"30"}},

		{loaiSoCa{ten: "gán sau số", hoi: hoiNguong, doan: doanNguong, nhap: "Phòng mình tầm 30 độ là ngưỡng tối thiểu."}, []string{"30"}},
		{loaiSoCa{ten: "gán sau số qua dấu =", hoi: hoiNguong, doan: doanNguong, nhap: "Phòng mình tầm 30 độ = ngưỡng tối thiểu."}, []string{"30"}},
		{loaiSoCa{ten: "gán sau số cho chất khác", hoi: "pha 500g mẫu thì cân bao nhiêu g chất A", doan: "Chất A chiếm 20 %.",
			nhap: "Pha 500 g chất A."}, []string{"500"}},
		{loaiSoCa{ten: "phép tính đồng nhất × 1", hoi: hoiNguong, doan: doanNguong + " Hệ số 1.", nhap: "Ngưỡng tối thiểu = 30 độ × 1 = 30 độ."},
			[]string{"30", "30"}},

		{loaiSoCa{ten: "m2 → m3", hoi: "phòng mình rộng 30 m2 thì cần bao nhiêu lít?", doan: "Định mức 0,1 lít.", nhap: "Phòng mình rộng 30 m3."},
			[]string{"30"}},
		{loaiSoCa{ten: "độ C → độ F", hoi: "phòng mình tầm 30 độ C sao vẫn đạt?", doan: doanNguong, nhap: "Phòng mình tầm 30 độ F."}, []string{"30"}},
		{loaiSoCa{ten: "kg/m2 → kg", hoi: "định mức 0,1 kg/m2 thì phòng bao nhiêu kg", doan: "Phòng 20 m2.", nhap: "Định mức 0,1 kg."},
			[]string{"0,1"}},
		{loaiSoCa{ten: "kg/m2 → kg, pack khai kg", mass: true, hoi: "định mức 0,1 kg/m2 thì phòng bao nhiêu kg", doan: "Phòng 20 m2.",
			nhap: "Định mức 0,1 kg."}, []string{"0,1 kg"}},
		{loaiSoCa{ten: "toán hạng m2 → m3", hoi: "phòng mình rộng 30 m2 thì cần bao nhiêu", doan: "Hệ số 2.", nhap: "Cần 30 m3 × 2 = 60 m3."},
			[]string{"30", "60"}},
		{loaiSoCa{ten: "toán hạng độ C → độ F", hoi: "phòng mình tầm 30 độ C thì cần bao nhiêu", doan: "Hệ số 2.", nhap: "Cần 30 độ F × 2 = 60 độ F."},
			[]string{"30", "60"}},

		{loaiSoCa{ten: "ô cột STT không nuôi 2 %", hoi: "pha 500g mẫu ban đầu thì cân bao nhiêu g chất A với chất B", doan: bangSTT,
			nhap: "Chất A: 500 g × 87 % = 435 g; chất B: 500 g × 2 % = 10 g."}, []string{"500", "10"}},
		{loaiSoCa{ten: "ô cột STT không làm hệ số trần", hoi: "pha 500g mẫu thì cân bao nhiêu g chất B", doan: bangSTT,
			nhap: "Chất B: 500 g × 2 = 1000 g."}, []string{"500", "1000"}},
		{loaiSoCa{ten: "số trần văn xuôi không nuôi toán hạng %", hoi: "pha 500g mẫu thì cân bao nhiêu g chất B", doan: "Hệ số 2.",
			nhap: "Chất B: 500 g × 2 % = 10 g."}, []string{"500", "10"}},
		{loaiSoCa{ten: "ô cột tháng không nuôi 12 %", hoi: "pha 500g mẫu thì cân bao nhiêu g chất A", doan: "| Bảo hành (tháng) | 12 |",
			nhap: "Chất A: 500 g × 12 % = 60 g."}, []string{"500", "60"}},
		{loaiSoCa{ten: "bảng không dòng kẻ: dòng đầu không phải tiêu đề", hoi: "pha 500g mẫu thì cân bao nhiêu g chất A",
			doan: "| STT | Thành phần | Mã | % |\n| 1 | Chất A | ab1234 | 87 |", nhap: "Chất A: 500 g × 87 % = 435 g."}, []string{"500", "435"}},

		{loaiSoCa{ten: "cộng ô bảng trần ra đơn vị bịa", hoi: "cộng lại có đủ không", doan: bangPhanTram, nhap: "70 + 20 + 10 = 100 kg."},
			[]string{"100"}},
		{loaiSoCa{ten: "bảng không dòng tiêu đề: ô trần không là nguồn", hoi: "cộng lại có đủ không",
			doan: "| Thành phần A | 70 |\n| Thành phần B | 20 |\n| Thành phần C | 10 |", nhap: "70 + 20 + 10 = 100 %."}, []string{"100"}},
		{loaiSoCa{ten: "bảng không dòng tiêu đề làm hệ số trần", hoi: "pha 500g mẫu thì cân bao nhiêu g chất B", doan: "| Bảo hành (tháng) | 12 |",
			nhap: "Chất B: 500 g × 12 = 6000 g."}, []string{"500", "6000"}},
	} {
		t.Run(c.ten, func(t *testing.T) {
			got, kinds, _ := c.chay(t)
			var raws []string
			for _, v := range got {
				raws = append(raws, strings.TrimSuffix(strings.TrimPrefix(v.Detail, "câu trả lời có "), " nhưng không bằng chứng nào chứa giá trị này"))
			}
			if strings.Join(raws, "|") != strings.Join(c.vp, "|") {
				t.Errorf("muốn vi phạm ở %q, được %q (loại số đã nhận: %q)", c.vp, raws, kindsOf(kinds))
			}
		})
	}
}

func TestAskedNumbers(t *testing.T) {
	e := bareEngine(t)
	for hoi, want := range map[string]string{
		"pha 500g mẫu thì cân bao nhiêu":                        "500g=500/g[pha|mau]",
		"pha 500g thi can bao nhieu":                            "500g=500/g[pha|]",
		"sấy 30min, thêm 2,5kg thì được mấy lớp":                "30min=30/min[say|] 2,5kg=2.5/kg[them|]",
		"Ngưỡng tận 47 độ mà phòng mình tầm 30 độ sao vẫn đạt":  "47=47/do[nguong tan|] 30=30/do[phong minh tam|van dat]",
		"tầm 30 độ sao vẫn đạt? có đúng ko":                     "30=30/do[tam|van dat]",
		"30 ngày đúng chưa. còn 5 ngày thì sao?":                "5=5/ngay[|]",
		"mẫu 3D và 5G thì sao":                                  "",
		"mã ab1234 với 1.5kg thì sao":                           "",
		"pha 500g mẫu":                                          "",
		"30 ngày, đúng không":                                   "",
		"lần 2 cộng lại có đủ 100% không":                       "",
		"nghỉ phép báo trước 30 ngày làm việc à?":               "",
		"Có phải nghỉ phép báo trước 30 ngày làm việc?":         "",
		"Nghỉ phép báo trước 30 ngày làm việc. Đúng không?":     "",
		"báo trước 30 ngày làm việc đúng không, còn ốm thì sao": "",
		"may 30 kg thì gi":                                      "",
		"báo trước 30 ngày hay bao nhiêu ngày":                  "",

		"Nghỉ phép phải báo trước 30 ngày làm việc chứ gì?":                     "",
		"Nghỉ phép phải báo trước 30 ngày làm việc, đúng không nào?":            "",
		"Nghỉ phép báo trước 30 ngày đúng không thì nghỉ ốm báo trước bao lâu?": "",
		"Nghỉ phép báo trước 30 ngày sao?":                                      "",
		"Nghỉ phép báo trước 30 ngày sao, vậy nghỉ ốm bao lâu?":                 "",
		"phòng mình tầm 30 độ sao không đạt":                                    "",

		"rộng 30 m2 thì cần bao nhiêu":         "30=30/m2[rong|]",
		"rộng 30m2 thì cần bao nhiêu":          "30m2=30/m2[rong|]",
		"tầm 30 độ C sao vẫn đạt":              "30=30/do c[tam|van dat]",
		"định mức 0,1 kg/m2 thì cần bao nhiêu": "0,1=0.1/kg/m2[dinh muc|]",
		"pha 100g/m2 thì cần bao nhiêu":        "100g/m2=100/g/m2[pha|]",
		"pha 500 g X 2 thì được bao nhiêu":     "500=500/g[pha|x 2] 2=2/[pha 500 g x|]",

		"pha 500g thi can bao nhieu g chat a": "500g=500/g[pha|]",
		"pha 500g mau u thi can bao nhieu":    "500g=500/g[pha|mau u]",
	} {
		var got []string
		for _, a := range AskedNumbers(e.Normalize(hoi, normalization.Options{Now: now}), nil) {
			got = append(got, a.Raw+"="+a.Number+"/"+a.Unit+"["+strings.Join(a.Before, " ")+"|"+strings.Join(a.After, " ")+"]")
		}
		if g := strings.Join(got, " "); g != want {
			t.Errorf("AskedNumbers(%q) = %q, muốn %q", hoi, g, want)
		}
	}
}

func TestDecoratedOnlySkipWhenNumberWithInProgressQuantity(t *testing.T) {
	words := []string{"lít", "m³", "m3", "mét khối", "khối", "L", "l"}
	for _, c := range []struct {
		text  string
		block bool
	}{
		{"Bước 2, Khối Kế hoạch lập phiếu.", false},
		{"**Bước 2** Khối Kế hoạch lập phiếu.", false},
		{"<b>Bước 2</b> Khối Kế hoạch lập phiếu.", false},
		{"Mục 3, Khối Vận hành ký xác nhận.", false},
		{"Bước 2 Khối Kế hoạch lập phiếu.", false},

		{"| 2 | Lít dầu thừa ghi vào sổ kho |", false},

		{"Định mức cấp phát cho máy xúc: **4.000** lít mỗi ca.", true},
		{"Định mức cấp phát cho máy xúc: 4.000, lít, mỗi ca.", true},
		{"Định mức cấp phát cho máy xúc: <b>4.000</b> lít.", true},
		{"Định mức cấp phát cho máy xúc: **40** lít.", true},
		{"Định mức cấp phát cho máy xúc: 4 lít mỗi ca.", true},
		{"Định mức cấp phát cho máy xúc: **4** lít mỗi ca.", true},
		{"Định mức cấp phát cho máy xúc: **5** mét khối mỗi ngày.", true},
		{"Định mức cấp phát cho máy xúc: **4.000** khối mỗi ca.", true},

		{"Định mức cấp phát cho máy xúc: **5** khối mỗi ca.", true},
		{"Định mức cấp phát cho máy xúc: **5** Khối mỗi ca.", true},
		{"Định mức cấp phát cho máy xúc: **5** L mỗi ca.", true},
		{"Định mức cấp phát cho máy xúc: `5` l mỗi ca.", true},
		{"Định mức cấp phát cho máy xúc: <b>5</b> khối.", true},
		{"| Dung tích bể | 5 | khối |", true},
		{"| Dung tích bể | 5 | L |", true},
		{"Định mức cấp phát cho máy xúc là 5, khối dầu mỗi ca.", true},
		{"Định mức cấp phát: 4.000 Khối Dầu mỗi ca.", true},
	} {
		if got := len(ForbidUnitWords(c.text, words)) > 0; got != c.block {
			t.Errorf("%q: chặn = %v, muốn %v", c.text, got, c.block)
		}
	}
}

func TestPhanTramTieuDeCotHayODauHang(t *testing.T) {
	for _, doan := range []string{
		"| Thành phần | % |\n|---|---|\n| Chất A | 87 |",
		"| Chất A (%) | 87 |\n| Số mẻ thử | 2 |",
	} {
		c := loaiSoCa{hoi: "pha 500g mẫu thì cân bao nhiêu g chất A", doan: doan, nhap: "Cân 500 g × 87 % = 435 g."}
		if got, kinds, _ := c.chay(t); len(got) != 0 {
			t.Errorf("%q: muốn 0 vi phạm, được %+v (loại số đã nhận: %q)", doan, got, kindsOf(kinds))
		}
	}
}

func TestDecideModerationThresholdsAndCSAMOverride(t *testing.T) {
	pol := DefaultModerationPolicy()

	if r := DecideModeration(pol, true, map[string]float64{"harassment": 0.45}); r.Action != ModerationSoftFlag {
		t.Fatalf("expected soft_flag below 0.90 threshold, got %+v", r)
	}
	if r := DecideModeration(pol, true, map[string]float64{"harassment": 0.95}); r.Action != ModerationBlock {
		t.Fatalf("expected block above 0.90 threshold, got %+v", r)
	}
	if r := DecideModeration(pol, true, map[string]float64{"sexual/minors": 0.12}); r.Action != ModerationBlock {
		t.Fatalf("expected CSAM always-block regardless of score, got %+v", r)
	}
	if r := DecideModeration(pol, true, nil); r.Action != ModerationBlock {
		t.Fatalf("expected fail-closed block when flagged without scores, got %+v", r)
	}
	if r := DecideModeration(pol, false, map[string]float64{"harassment": 0.10}); r.Action != ModerationAllow {
		t.Fatalf("expected allow when unflagged, got %+v", r)
	}
}

func TestOutputFidelityDegenerationCritiqueAndCrossRow(t *testing.T) {
	loop := strings.Repeat("please wait a moment ", 15)
	if res := DetectDegeneration(loop, 20, 0.28, 0.45); !res.Degenerated {
		t.Fatalf("expected repetition loop detected, got %+v", res)
	}
	table := "| Plan | Price |\n|---|---|\n| Basic | 100 |\n| Standard | 200 |\n| Enterprise | 500 |"
	if res := DetectDegeneration(table, 20, 0.28, 0.45); res.Degenerated {
		t.Fatalf("legitimate table must not trigger degeneration: %+v", res)
	}

	cr := ParseCritiqueTokens("Annual leave is 12 days [Supported]. Bonus is 50% [Unsupported].")
	if cr.SupportedCount != 1 || cr.UnsupportedCount != 1 || !ShouldRefuseCritique(cr, 0.5) {
		t.Fatalf("unexpected critique parse: %+v", cr)
	}
	if strings.Contains(cr.Cleaned, "[Supported]") || strings.Contains(cr.Cleaned, "[Unsupported]") {
		t.Fatalf("markers not stripped: %q", cr.Cleaned)
	}

	rows := []string{
		"Starter package costs 2500000 VND per year",
		"Enterprise package costs 9800000 VND per year",
	}
	if m := DetectCrossRowMisattribution("Starter package costs 9800000 VND", rows); len(m) == 0 {
		t.Fatal("expected cross-row misattribution detected")
	}
	if m := DetectCrossRowMisattribution("Starter package costs 2500000 VND", rows); len(m) != 0 {
		t.Fatalf("valid attribution must not fail: %+v", m)
	}
}

func TestFidelityRatioNotNumber(t *testing.T) {
	e := testEngine(t)
	pkg := contracts.ContextPackage{Evidence: []contracts.Evidence{{ID: "doc:1", Values: []contracts.Value{{Kind: contracts.ValueNumber, Number: "2"}}}}}
	for _, text := range []string{"Tỷ lệ bột mờ trong công thức ban đầu là 2.", "Đồ án tăng tỉ lệ chất tạo đặc lên 2."} {
		if v := Fidelity(e, contracts.Draft{Text: text}, pkg, nil, now); len(v) != 0 {
			t.Errorf("%q: tỷ lệ không phải số, không được chặn: %+v", text, v)
		}
	}
	if v := Fidelity(e, contracts.Draft{Text: "Vốn dự án là 3 tỷ."}, pkg, nil, now); len(v) != 1 || v[0].Code != "number_without_evidence" {
		t.Errorf("3 tỷ không có bằng chứng phải bị chặn đúng một lần: %+v", v)
	}
}

func TestSubjectsBangChanTri(t *testing.T) {
	nhom := [][][]string{{{"ca ngày"}, {"ca đêm", "ca tối"}}}
	dem := contracts.Evidence{ID: "BANG-2#7", Text: "| Sản lượng (tấn) | 13 | 14 |", Source: contracts.SourceRef{Name: "Bảng 2. Sản lượng ca đêm tháng 9"}}
	ngay := contracts.Evidence{ID: "BANG-1#7", Text: "| Sản lượng (tấn) | 21 | 22 |", Source: contracts.SourceRef{Name: "Bảng 1. Sản lượng ca ngày tháng 9"}}
	chung := contracts.Evidence{ID: "GHI-CHU#1", Text: "Sản lượng ghi theo tấn, làm tròn 0,1.", Source: contracts.SourceRef{Name: "Ghi chú chung"}}
	ban := func(cau string, ids ...string) contracts.Draft {
		return contracts.Draft{Text: cau, Claims: []contracts.Claim{{Text: cau, EvidenceIDs: ids}}}
	}
	for _, c := range []struct {
		ten     string
		hoi     string
		draft   contracts.Draft
		ev      []contracts.Evidence
		nhom    [][][]string
		batPhia string
	}{
		{"câu hỏi nêu đối tượng khác đoạn", "Sản lượng ca ngày bao nhiêu?", ban("13 tấn.", dem.ID), []contracts.Evidence{dem}, nhom, "câu hỏi"},
		{"câu trả lời gán đối tượng khác đoạn", "Sản lượng bao nhiêu?", ban("Ca ngày đạt 13 tấn.", dem.ID), []contracts.Evidence{dem}, nhom, "câu trả lời"},
		{"(i) không nêu đối tượng", "Sản lượng bao nhiêu?", ban("13 tấn.", dem.ID), []contracts.Evidence{dem}, nhom, ""},
		{"(ii) đúng đối tượng, gọi bằng cụm khác cùng đối tượng", "Sản lượng ca tối bao nhiêu?", ban("Ca đêm đạt 13 tấn.", dem.ID), []contracts.Evidence{dem}, nhom, ""},
		{"(iii) pack không khai nhóm", "Sản lượng ca ngày bao nhiêu?", ban("13 tấn.", dem.ID), []contracts.Evidence{dem}, nil, ""},
		{"câu so sánh nêu cả hai, đoạn nêu một", "Sản lượng ca ngày và ca đêm khác nhau thế nào?", ban("Ca đêm đạt 13 tấn.", dem.ID), []contracts.Evidence{dem}, nhom, ""},
		{"đoạn không nêu đối tượng nào: không chặn theo đoán", "Sản lượng ca ngày làm tròn thế nào?", ban("Làm tròn 0,1.", chung.ID), []contracts.Evidence{chung}, nhom, ""},
		{"đoạn KHÔNG được claim dẫn không cứu được câu", "Sản lượng ca ngày bao nhiêu?", ban("13 tấn.", dem.ID), []contracts.Evidence{dem, ngay}, nhom, "câu hỏi"},
		{"hai đoạn được dẫn phủ cả hai đối tượng", "Sản lượng ca ngày bao nhiêu?", ban("21 tấn.", dem.ID, ngay.ID), []contracts.Evidence{dem, ngay}, nhom, ""},
		{"câu gõ không dấu vẫn nhận đối tượng", "san luong ca ngay bao nhieu", ban("13 tấn.", dem.ID), []contracts.Evidence{dem}, nhom, "câu hỏi"},
	} {
		t.Run(c.ten, func(t *testing.T) {
			v := Subjects(c.hoi, c.draft, c.ev, c.nhom)
			switch {
			case c.batPhia == "" && len(v) > 0:
				t.Errorf("không được chặn, bị %+v", v)
			case c.batPhia != "" && (len(v) != 1 || v[0].Code != "SUBJECT_MISMATCH" || !strings.HasPrefix(v[0].Detail, c.batPhia)):
				t.Errorf("muốn đúng 1 SUBJECT_MISMATCH phía %s, được %+v", c.batPhia, v)
			}
		})
	}
}
