// Institution details shown across the portal (masthead, footer, directory,
// the People screen's faculty picker). Source: https://pust.ac.bd, read 2026-12-07.
// Only office contacts are listed; personal phones and addresses are left out.
// Update this file when an office holder changes.

export const UNIVERSITY = {
  name: 'Pabna University of Science and Technology',
  nameBn: 'পাবনা বিজ্ঞান ও প্রযুক্তি বিশ্ববিদ্যালয়',
  short: 'PUST',
  location: 'Rajapur, Pabna, Bangladesh',
  founded: 2008,
  phone: '+880 2588 842742',
  fax: '+880 2588 845173',
  email: 'registraroffice@pust.ac.bd',
  website: 'https://pust.ac.bd',
}

export const EXAM_OFFICE = {
  name: 'Office of the Controller of Examinations',
  nameBn: 'পরীক্ষা নিয়ন্ত্রণ বিভাগ',
  email: 'controller@pust.ac.bd',
  phone: '+880 2588 844965',
  url: 'https://pust.ac.bd/administration/Controller-Office',
  officers: [
    { name: 'Md. Moniruzzaman', title: 'Additional Controller of Examinations' },
    { name: 'Towhida Khanam', title: 'Additional Registrar' },
    { name: 'Siragul Islam', title: 'Assistant Exam Controller' },
    { name: 'Md. Zahidul Alam', title: 'Assistant Registrar' },
    { name: 'Md. Rakib Hosen Miazi', title: 'Section Officer' },
  ],
}

export const ADMINISTRATION = [
  { name: 'Prof. Dr. Abul Hasnat Md. Shamim', title: 'Vice-Chancellor', email: 'vc@pust.ac.bd', phone: '+880 2588 842379' },
  { name: 'Prof. Dr. Md. Nazrul Islam', title: 'Pro-Vice-Chancellor', email: 'provc@pust.ac.bd', phone: '+880 2588 844111' },
  { name: 'Prof. Dr. Md. Shamim Ahsan', title: 'Treasurer', email: 'treasurer@pust.ac.bd', phone: '+880 2588 844963' },
  { name: 'Bijon Kumar Brahma', title: 'Registrar', email: 'registrar@pust.ac.bd', phone: '+880 2588 845193' },
  { name: 'Dr. Md. Anwar Hossain', title: 'Dean, Faculty of Engineering and Technology', email: 'dean.et@pust.ac.bd' },
]

export const DEPARTMENT = {
  name: 'Department of Computer Science and Engineering',
  nameBn: 'কম্পিউটার সায়েন্স অ্যান্ড ইঞ্জিনিয়ারিং বিভাগ',
  short: 'CSE',
  faculty: 'Faculty of Engineering and Technology',
  email: 'cse@pust.ac.bd',
  phone: '+880 2588 844876',
  url: 'https://pust.ac.bd/academic/departments/dept_teachers/D01',
  chairman: 'Dr. Md. Abdur Rahim',
}

// CSE teachers, in the department's own order. onLeave: on study leave.
export const CSE_FACULTY = [
  { name: 'Dr. Md. Abdur Rahim', title: 'Professor & Chairman', email: 'rahim@pust.ac.bd' },
  { name: 'Md. Shafiul Azam', title: 'Associate Professor', email: 'msacse@pust.ac.bd' },
  { name: 'S. M. Hasan Sazzad Iqbal', title: 'Associate Professor', email: 'sazzad@pust.ac.bd' },
  { name: 'Dr. Md. Toukir Ahmed', title: 'Associate Professor', email: 'toukir@pust.ac.bd' },
  { name: 'Dr. Md. Khaled Ben Islam', title: 'Associate Professor', email: 'khaled@pust.ac.bd' },
  { name: 'Md. Mursalin', title: 'Assistant Professor', email: 'mursalin@pust.ac.bd', onLeave: true },
  { name: 'Md. Kislu Noman', title: 'Assistant Professor', email: 'noman@pust.ac.bd', onLeave: true },
  { name: 'Md. Mahmudul Hasan', title: 'Assistant Professor', email: 'mahmudul.cse@pust.ac.bd', onLeave: true },
  { name: 'Dr. Md. Niaz Imtiaz', title: 'Assistant Professor', email: 'niaz.cse@pust.ac.bd' },
  { name: 'Nitun Kumar Podder', title: 'Assistant Professor', email: 'nitun@pust.ac.bd' },
  { name: 'Nakib Aman', title: 'Assistant Professor', email: 'nakib.cse@pust.ac.bd' },
]

export const CSE_STAFF = [
  { name: 'Md. Tipu Sultan', title: 'Senior Technical Officer' },
  { name: 'Md. Sazzadul Islam', title: 'Section Officer' },
  { name: 'Md. Gagiur Rahman', title: 'Technical Officer' },
  { name: 'Md. Ali Salman', title: 'Technical Officer' },
  { name: 'Asma Hoque', title: 'Section Officer G-2 (Academic)' },
]
